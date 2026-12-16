package run

import (
	"cmp"
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Capabilities struct {
	Subagents    bool
	Compaction   bool
	SkillsByPath bool
}

var defaultCapabilities = Capabilities{Subagents: true, Compaction: true}

type ModelPolicy interface {
	Pick(ctx context.Context, chosen domain.Model) domain.Model
	Session(ctx context.Context, p domain.Persona, recorded domain.Model) string
}

type Provider struct {
	Gate         RuntimeGate
	Capabilities Capabilities
	Models       ModelPolicy
}

func (s *Service) WithProvider(kind domain.RuntimeKind, p Provider) *Service {
	if s.providers == nil {
		s.providers = map[domain.RuntimeKind]Provider{}
	}
	s.providers[kind] = p
	return s
}

func (s *Service) providerOf(kind domain.RuntimeKind) (Provider, bool) {
	if p, ok := s.providers[kind]; ok {
		return p, true
	}
	p, ok := s.providers[domain.RuntimeClaude]
	return p, ok
}

func (s *Service) CapabilitiesOf(ctx context.Context, persona domain.PersonaID) Capabilities {
	p, err := s.repo.Get(ctx, persona)
	if err != nil {
		return defaultCapabilities
	}
	return s.capabilitiesFor(p)
}

func (s *Service) capabilitiesFor(p domain.Persona) Capabilities {
	if own, ok := s.providers[p.Runtime()]; ok {
		return own.Capabilities
	}
	return defaultCapabilities
}

func (s *Service) pickModel(ctx context.Context, p domain.Persona, chosen domain.Model) domain.Model {
	provider, ok := s.providerOf(p.Runtime())
	if !ok || provider.Models == nil {
		return chosen
	}
	return provider.Models.Pick(ctx, chosen)
}

func (s *Service) sessionModel(ctx context.Context, p domain.Persona, recorded domain.Model) string {
	provider, ok := s.providerOf(p.Runtime())
	if !ok || provider.Models == nil {
		return recorded.String()
	}
	return provider.Models.Session(ctx, p, recorded)
}

func (s *Service) gates() []RuntimeGate {
	kinds := make([]domain.RuntimeKind, 0, len(s.providers))
	for kind := range s.providers {
		kinds = append(kinds, kind)
	}
	slices.SortFunc(kinds, func(a, b domain.RuntimeKind) int {
		return cmp.Compare(slices.Index(domain.RuntimeKinds, a), slices.Index(domain.RuntimeKinds, b))
	})
	gates := make([]RuntimeGate, 0, len(kinds))
	for _, kind := range kinds {
		gates = append(gates, s.providers[kind].Gate)
	}
	return gates
}

type availableModels struct{ checker ModelChecker }

func ClaudeModels(checker ModelChecker) ModelPolicy { return availableModels{checker} }

func (m availableModels) Session(_ context.Context, _ domain.Persona, recorded domain.Model) string {
	return recorded.String()
}

func (m availableModels) Pick(ctx context.Context, model domain.Model) domain.Model {
	if m.checker == nil {
		return model
	}
	for _, name := range append([]string{model.String()}, domain.ClaudeFallbacks(model.String())...) {
		ok, err := m.checker.ModelAvailable(ctx, name)
		if err != nil {
			return model
		}
		if !ok {
			continue
		}
		if name == model.String() {
			return model
		}
		if fallback, err := domain.ParseModel(name); err == nil {
			return fallback
		}
	}
	return model
}

type ModelPick func(tier domain.ModelTier, models []domain.ListedModel) string

type listedModels struct {
	lister ModelLister
	pick   ModelPick
}

func CodexModels(lister ModelLister) ModelPolicy { return listedModels{lister, domain.CodexModelFor} }

func AntigravityModels(lister ModelLister) ModelPolicy {
	return listedModels{lister, domain.AntigravityModelFor}
}

func (m listedModels) Pick(_ context.Context, chosen domain.Model) domain.Model { return chosen }

func (m listedModels) Session(ctx context.Context, p domain.Persona, _ domain.Model) string {
	return ResolveListedModel(ctx, m.lister, m.pick, p.ModelName(), p.ModelTier())
}

func ResolveCodexModel(ctx context.Context, lister ModelLister, name domain.Model, tier domain.ModelTier) string {
	return ResolveListedModel(ctx, lister, domain.CodexModelFor, name, tier)
}

func ResolveAntigravityModel(ctx context.Context, lister ModelLister, name domain.Model, tier domain.ModelTier) string {
	return ResolveListedModel(ctx, lister, domain.AntigravityModelFor, name, tier)
}

func ResolveListedModel(ctx context.Context, lister ModelLister, pick ModelPick, name domain.Model, tier domain.ModelTier) string {
	if name.Set() {
		return name.String()
	}
	if lister == nil {
		return ""
	}
	listed, err := lister.Models(ctx)
	if err != nil {
		return ""
	}
	models := make([]domain.ListedModel, len(listed))
	for i, m := range listed {
		models[i] = domain.ListedModel{ID: m.ID, Name: m.Name, Description: m.Description, Default: m.Default}
	}
	return pick(tier, models)
}
