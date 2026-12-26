package shares

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Service struct {
	repo   Repository
	disk   Disk
	places Places
	env    Environment
	log    *slog.Logger

	downloads Downloads
}

func New(repo Repository, disk Disk, places Places, env Environment) *Service {
	return &Service{repo: repo, disk: disk, places: places, env: env, log: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) WithDownloads(d Downloads) *Service {
	s.downloads = d
	return s
}

func (s *Service) Share(ctx context.Context, run domain.RunID, in domain.ShareRequest) (string, error) {
	ctx = context.WithoutCancel(ctx)
	if err := in.CheckCount(); err != nil {
		return "", err
	}
	origin, err := s.places.OriginOf(ctx, run)
	if err != nil {
		return "", err
	}
	switch origin.In {
	case domain.AskedInConversation, domain.AskedInTask, domain.AskedInResearch:
	default:
		return "", fmt.Errorf("%w: this run shares no files", domain.ErrConflict)
	}
	folders, err := s.places.FoldersOf(ctx, run)
	if err != nil {
		return "", err
	}
	input, bodies, err := s.read(ctx, folders, in)
	defer func() {
		for _, body := range bodies {
			body.Close()
		}
	}()
	if err != nil {
		return "", err
	}
	id, err := domain.ParseShareID(s.env.NewID())
	if err != nil {
		return "", err
	}
	share, events, err := domain.AddShare(id, domain.ShareOrigin{Persona: origin.Persona, Run: run, Task: origin.Task}, input, s.env.Now())
	if err != nil {
		return "", err
	}
	files := share.Files()
	stored := make([]Stored, 0, len(files))
	for i, f := range files {
		stored = append(stored, Stored{File: f, Body: bodies[i]})
	}
	if err := s.disk.Put(ctx, id, stored); err != nil {
		return "", err
	}
	if err := s.repo.AddShare(ctx, share, events...); err != nil {
		return "", errors.Join(err, s.disk.Remove(ctx, id))
	}
	return share.AddedText(), nil
}

func (s *Service) read(ctx context.Context, folders []string, in domain.ShareRequest) (domain.ShareInput, []io.ReadSeekCloser, error) {
	out := domain.ShareInput{Title: in.Title, Note: in.Note}
	var bodies []io.ReadSeekCloser
	scan := func(path string) (domain.ShareFileInput, error) {
		body, err := s.disk.OpenIn(ctx, folders, path)
		if err != nil {
			return domain.ShareFileInput{}, err
		}
		bodies = append(bodies, body)
		content, err := domain.ReadShareContent(io.LimitReader(body, domain.MaxShareBytes+1))
		if err != nil {
			return domain.ShareFileInput{}, fmt.Errorf("%w: files: %s cannot be read: %v", domain.ErrInvalid, path, err)
		}
		return domain.ShareFileInput{Name: path, Content: content}, nil
	}
	side := func(path string) (domain.ShareFileInput, error) {
		if strings.TrimSpace(path) == "" {
			return domain.ShareFileInput{}, nil
		}
		return scan(path)
	}
	for _, path := range in.Files {
		file, err := scan(path)
		if err != nil {
			return domain.ShareInput{}, bodies, err
		}
		out.Files = append(out.Files, file)
	}
	for _, p := range in.Pairs {
		before, beforeErr := side(p.Before)
		after, afterErr := side(p.After)
		if err := cmp.Or(beforeErr, afterErr); err != nil {
			return domain.ShareInput{}, bodies, fmt.Errorf("pairs: %q: %w", strings.TrimSpace(p.Label), err)
		}
		out.Pairs = append(out.Pairs, domain.SharePairInput{Label: p.Label, Before: before, After: after})
	}
	return out, bodies, nil
}

func (s *Service) Remove(ctx context.Context, id string) (domain.Share, error) {
	ctx = context.WithoutCancel(ctx)
	shareID, err := domain.ParseShareID(id)
	if err != nil {
		return domain.Share{}, err
	}
	removed, err := s.repo.UpdateShare(ctx, shareID, func(share domain.Share) (domain.Share, []domain.Event, error) {
		next, events := share.Remove(s.env.Now())
		return next, events, nil
	})
	if err != nil {
		return domain.Share{}, err
	}
	if err := s.disk.Remove(ctx, shareID); err != nil {
		s.log.WarnContext(ctx, "shares: the files of a removed share could not be deleted", "share", id, "error", err)
	}
	return removed, nil
}

func (s *Service) List(ctx context.Context, persona, task string) (Listing, error) {
	var filter Filter
	if persona != "" {
		id, err := domain.ParsePersonaID(persona)
		if err != nil {
			return Listing{}, err
		}
		filter.Persona = id
	}
	if task != "" {
		id, err := domain.ParseTaskID(task)
		if err != nil {
			return Listing{}, err
		}
		filter.Task = id
	}
	return s.repo.Shares(ctx, filter)
}

type Content struct {
	File    domain.SharedFile
	Body    io.ReadSeekCloser
	ModTime time.Time
}

func (s *Service) locate(ctx context.Context, id, n string) (domain.ShareID, domain.SharedFile, domain.Share, error) {
	shareID, err := domain.ParseShareID(id)
	if err != nil {
		return "", domain.SharedFile{}, domain.Share{}, fmt.Errorf("%w: share %s", domain.ErrNotFound, id)
	}
	share, err := s.repo.GetShare(ctx, shareID)
	if err != nil {
		return "", domain.SharedFile{}, domain.Share{}, err
	}
	number, err := strconv.Atoi(n)
	file, found := share.File(number)
	if err != nil || !found || share.Removed() {
		return "", domain.SharedFile{}, domain.Share{}, domain.NotFound("share", shareID)
	}
	return shareID, file, share, nil
}

func (s *Service) Content(ctx context.Context, id, n, name string) (Content, error) {
	shareID, file, share, err := s.locate(ctx, id, n)
	if err != nil {
		return Content{}, err
	}
	if file.Name != name {
		return Content{}, domain.NotFound("share", shareID)
	}
	body, err := s.disk.Open(ctx, shareID, file.StoredName())
	if err != nil {
		return Content{}, err
	}
	return Content{File: file, Body: body, ModTime: share.CreatedAt()}, nil
}

func (s *Service) Save(ctx context.Context, id, n string) (string, error) {
	if s.downloads == nil {
		return "", &domain.ConflictError{Reason: "this engine has no Downloads folder to save into"}
	}
	shareID, file, _, err := s.locate(ctx, id, n)
	if err != nil {
		return "", err
	}
	body, err := s.disk.Open(ctx, shareID, file.StoredName())
	if err != nil {
		return "", err
	}
	defer body.Close()
	return s.downloads.Save(ctx, file.Name, body)
}

type Picture struct {
	Media string
	Body  io.ReadSeekCloser
}

func (s *Service) Reference(ctx context.Context, run, path string) (Picture, error) {
	runID := domain.RunID(run)
	folders, err := s.places.FoldersOf(ctx, runID)
	if err != nil {
		return Picture{}, err
	}
	body, err := s.disk.OpenIn(ctx, folders, path)
	if err != nil {
		return Picture{}, err
	}
	media, err := pictureMedia(body)
	if err != nil {
		return Picture{}, errors.Join(err, body.Close())
	}
	return Picture{Media: media, Body: body}, nil
}

func pictureMedia(body io.ReadSeeker) (string, error) {
	head, err := io.ReadAll(io.LimitReader(body, domain.ShareHeadBytes))
	if err != nil {
		return "", err
	}
	media, ok := domain.ImageMediaOf(head)
	if !ok {
		return "", fmt.Errorf("%w: that file is not a picture", domain.ErrNotFound)
	}
	_, err = body.Seek(0, io.SeekStart)
	return media, err
}
