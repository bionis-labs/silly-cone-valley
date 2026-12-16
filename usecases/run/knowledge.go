package run

import "context"

func (s *Service) WithKnowledge(knowledge Knowledge) *Service {
	s.knowledge = knowledge
	return s
}

func (s *Service) offerKnowledge(ctx context.Context, a *actor, regular, section bool) {
	if s.knowledge == nil || s.settings.SkillsRoot == "" || !regular {
		return
	}
	dir := s.skillsDir(a.runID)
	text, err := s.knowledge.OfferKnowledge(ctx, a.runID, dir, section)
	if err != nil {
		s.settings.Logger.Warn("run: the knowledge could not be copied, the run starts without it", "run", a.runID.String(), "error", err)
		return
	}
	a.knowledgeDir, a.knowledgeSection = dir, text
}

func (s *Service) releaseKnowledge(ctx context.Context, a *actor) {
	if a.knowledgeDir == "" {
		return
	}
	if err := s.knowledge.ReleaseKnowledge(context.WithoutCancel(ctx), a.runID); err != nil {
		s.settings.Logger.Warn("run: the knowledge copies of a run could not be removed", "run", a.runID.String(), "error", err)
	}
}
