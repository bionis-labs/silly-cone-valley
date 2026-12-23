package bridges

import (
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

func settingsFacts(cfg config.Config) settings.Facts {
	return settings.Facts{
		Models:         settings.Models(cfg.Models),
		Windows:        settings.Windows(cfg.Windows),
		BuilderMemory:  cfg.BuilderMemory,
		ReviewerMemory: cfg.ReviewerMemory,
		ResearchMemory: cfg.ResearchMemory,
		BuilderCompact: cfg.BuilderCompact,
		Breakers:       cfg.Breakers,
		Chrome:         cfg.Chrome,
		CLIUpdates:     cfg.CLIUpdates,
		SkillUpdates:   cfg.SkillUpdates,
		DefaultRuntime: cfg.DefaultRuntime,
		Standup:        settings.Standup(cfg.Standup),
		Team:           string(cfg.Team),
		LogLevel:       cfg.LogLevel.String(),
		MaxLive:        cfg.MaxLive,
		Set:            cfg.Set,
	}
}
