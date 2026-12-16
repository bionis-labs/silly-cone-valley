package skillfs

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	choicesName     = "choices.json"
	choicesVersion  = 1
	maxChoicesBytes = 64 << 10
	badTime         = "20060102T150405Z"
)

type choicesDTO struct {
	Version  int                        `json:"version"`
	Personas map[string]map[string]bool `json:"personas"`
}

type Choices struct {
	dir string
	now func() time.Time
	log *slog.Logger
}

func NewChoices(dir string, now func() time.Time, log *slog.Logger) *Choices {
	return &Choices{dir: dir, now: now, log: log}
}

func (c *Choices) Load(ctx context.Context) (domain.SkillChoices, error) {
	if err := ctx.Err(); err != nil {
		return domain.SkillChoices{}, err
	}
	root, err := os.OpenRoot(c.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.SkillChoices{}, nil
	}
	if err != nil {
		return domain.SkillChoices{}, fmt.Errorf("skillfs: open the skills folder: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(choicesName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return domain.SkillChoices{}, nil
	case err != nil:
		return domain.SkillChoices{}, fmt.Errorf("skillfs: look at the choices: %w", err)
	case !info.Mode().IsRegular() || info.Size() > maxChoicesBytes:
		return c.unusable(ctx, root, "it is a link, not a plain file, or too large")
	}
	file, err := root.Open(choicesName)
	if err != nil {
		return c.unusable(ctx, root, "it cannot be opened")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxChoicesBytes+1))
	if err != nil || len(data) > maxChoicesBytes {
		return c.unusable(ctx, root, "it cannot be read")
	}
	var dto choicesDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != choicesVersion {
		return c.unusable(ctx, root, "it is not a skill choices file of this version")
	}
	choices, err := domain.NewSkillChoices(dto.Personas)
	if err != nil {
		return c.unusable(ctx, root, err.Error())
	}
	return choices, nil
}

func (c *Choices) unusable(ctx context.Context, root *os.Root, reason string) (domain.SkillChoices, error) {
	bad := choicesName + ".bad-" + c.now().UTC().Format(badTime) + "-" + rand.Text()[:6]
	if err := root.Rename(choicesName, bad); err != nil {
		c.log.WarnContext(ctx, "skillfs: the skill choices file cannot be used and could not be moved aside, the defaults apply until it is saved again", "reason", reason, "error", err)
		return domain.SkillChoices{}, nil
	}
	c.log.WarnContext(ctx, "skillfs: the skill choices file cannot be used, it was moved aside and the role defaults apply", "moved_to", bad, "reason", reason)
	return domain.SkillChoices{}, nil
}

func (c *Choices) Save(ctx context.Context, choices domain.SkillChoices) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(choicesDTO{Version: choicesVersion, Personas: choices.Raw()})
	if err != nil {
		return fmt.Errorf("skillfs: encode the choices: %w", err)
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return fmt.Errorf("skillfs: make the skills folder: %w", err)
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return fmt.Errorf("skillfs: open the skills folder: %w", err)
	}
	defer root.Close()
	temporary := tempPrefix + "choices-" + rand.Text()
	if err := root.WriteFile(temporary, data, 0o600); err != nil {
		_ = root.Remove(temporary)
		return fmt.Errorf("skillfs: write the choices: %w", err)
	}
	if err := root.Rename(temporary, choicesName); err != nil {
		_ = root.Remove(temporary)
		return fmt.Errorf("skillfs: replace the choices: %w", err)
	}
	return nil
}
