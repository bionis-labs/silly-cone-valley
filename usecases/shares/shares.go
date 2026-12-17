package shares

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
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

func (s *Service) Share(ctx context.Context, run domain.RunID, title, note string, paths []string) (string, error) {
	ctx = context.WithoutCancel(ctx)
	if len(paths) == 0 || len(paths) > domain.MaxShareFiles {
		return "", fmt.Errorf("%w: files: must have 1 to %d paths, not %d", domain.ErrInvalid, domain.MaxShareFiles, len(paths))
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
	input := domain.ShareInput{Title: title, Note: note}
	for _, path := range paths {
		data, err := s.disk.Read(ctx, folders, path)
		if err != nil {
			return "", err
		}
		input.Files = append(input.Files, domain.ShareFileInput{Name: path, Data: data})
	}
	id, err := domain.ParseShareID(s.env.NewID())
	if err != nil {
		return "", err
	}
	share, events, err := domain.AddShare(id, domain.ShareOrigin{Persona: origin.Persona, Run: run, Task: origin.Task}, input, s.env.Now())
	if err != nil {
		return "", err
	}
	stored := make([]Stored, 0, len(input.Files))
	for _, f := range share.Files() {
		stored = append(stored, Stored{Name: f.StoredName(), Data: input.Files[f.N-1].Data})
	}
	if err := s.disk.Put(ctx, id, stored); err != nil {
		return "", err
	}
	if err := s.repo.AddShare(ctx, share, events...); err != nil {
		return "", errors.Join(err, s.disk.Remove(ctx, id))
	}
	return share.AddedText(), nil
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
	Data  []byte
}

func (s *Service) Reference(ctx context.Context, run, path string) (Picture, error) {
	runID := domain.RunID(run)
	folders, err := s.places.FoldersOf(ctx, runID)
	if err != nil {
		return Picture{}, err
	}
	data, err := s.disk.Read(ctx, folders, path)
	if err != nil {
		return Picture{}, err
	}
	media, ok := domain.ImageMediaOf(data)
	if !ok {
		return Picture{}, fmt.Errorf("%w: that file is not a picture", domain.ErrNotFound)
	}
	return Picture{Media: media, Data: data}, nil
}
