package run

import (
	"cmp"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultModel       = "haiku"
	defaultStopGrace   = 10 * time.Second
	defaultAnswerGrace = 2 * time.Second
)

type Settings struct {
	Model        string
	Live         func() domain.LiveSettings
	StopGrace    time.Duration
	AnswerGrace  time.Duration
	StartGap     time.Duration
	ResumeJitter func() time.Duration
	FreshTasks   func(domain.Role) bool
	CompactTasks func(domain.Role) bool
	EngineRoot   string
	Home         string
	SkillsRoot   string
	Logger       *slog.Logger
}

func (s Settings) normalized() Settings {
	s.Model = cmp.Or(s.Model, defaultModel)
	s.StopGrace = cmp.Or(s.StopGrace, defaultStopGrace)
	s.AnswerGrace = cmp.Or(s.AnswerGrace, defaultAnswerGrace)
	s.StartGap = cmp.Or(s.StartGap, defaultStartGap)
	s.Logger = cmp.Or(s.Logger, slog.New(slog.DiscardHandler))
	if s.Live == nil {
		s.Live = func() domain.LiveSettings { return domain.LiveSettings{} }
	}
	return s
}
