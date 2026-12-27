package run

import "github.com/bionis-labs/silly-cone-valley/domain"

func (a *actor) onEvent(e Event) bool {
	switch e := e.(type) {
	case SessionStarted:
		a.turnBegan(e)
	case Message:
		a.save(a.run.Said(domain.MessageRole(e.Role), e.Text, a.svc.env.Now()))
	case Delta:
		e.At = a.svc.env.Now()
		a.hub.publish(e)
	case ToolCompleted:
		completed := a.run.ToolCompleted(e.ToolUseID, e.IsError, e.Size, e.Output, a.svc.env.Now())
		a.save(completed)
		a.watched(completed, Decision{})
	case Usage:
		a.addUsage(e)
	case Context:
		a.context = e.Tokens
		a.keepConversation()
	case TurnCompleted:
		a.turnEnded(e)
	case Status:
		a.onStatus(e)
	case BackgroundChanged:
		changed := a.run.BackgroundChanged(e.Work, a.svc.env.Now())
		a.background.Store(&changed.Work)
		a.save(changed)
	case Unknown:
		a.save(a.run.RuntimeSaidSomethingUnknown(e.Raw, a.svc.env.Now()))
	case Exited:
		return a.exited(e)
	}
	return false
}

func (a *actor) turnBegan(e SessionStarted) {
	if state := a.run.State(); state == domain.RunStateStarting || state == domain.RunStateResuming {
		init := domain.RuntimeInit{CLIVersion: a.session.Info().Version, Tools: e.Tools, PermissionMode: e.PermissionMode, Note: e.Note}
		a.do(a.run.InitValidated(init, a.svc.env.Now()))
		a.openParked()
		return
	}
	a.do(a.run.TurnStarted())
}

func (a *actor) addUsage(u Usage) {
	a.usage.Input += u.Input
	a.usage.Output += u.Output
	a.usage.CacheRead += u.CacheRead
	a.usage.CacheWrite += u.CacheWrite
	a.usage.CostUSD += u.CostUSD
}

func (a *actor) turnEnded(e TurnCompleted) {
	result := domain.TurnResult{IsError: e.IsError, TerminalReason: e.TerminalReason, Usage: a.usage, Context: a.context}
	a.usage = domain.TokenUsage{}
	if !e.IsError {
		a.limited = false
		a.svc.limitCleared()
	}
	a.do(a.run.TurnCompleted(result, a.svc.env.Now()))
	if text := a.carryOnText; text != "" {
		a.carryOnText = ""
		if !a.svc.Lane().Paused {
			a.continueAfterLimit(text)
		}
	}
	if observer, ok := a.svc.observer.(TurnObserver); ok && !e.IsError {
		observer.TurnCompleted(a.run.ID())
	}
	if observer, ok := a.svc.observer.(TurnEndObserver); ok {
		observer.TurnEnded(a.run.ID())
	}
}

func (a *actor) onStatus(s Status) {
	if s.Kind == StatusAuthFailed {
		a.svc.pauseLane()
		a.svc.lookAgainAtRuntime(nil)
		a.beginEnd(endingAuthFailed)
		return
	}
	switch s.Kind {
	case StatusCompacted:
		a.save(a.run.Compacted(domain.CompactionDone, s.Tokens, s.Detail, a.svc.env.Now()))
		return
	case StatusCompactFail:
		a.save(a.run.Compacted(domain.CompactionFailed, s.Tokens, s.Detail, a.svc.env.Now()))
		return
	case StatusCompacting:
		a.svc.settings.Logger.Info("run: the conversation is being compacted", "run", a.run.ID().String())
		return
	}
	a.svc.recordWindow(s)
	a.svc.diagnose(s)
	if s.Kind == StatusUsageLimit {
		a.limited = true
		a.svc.settings.Logger.Warn("run: usage limit reached", "run", a.runID.String(), "resets_at", s.ResetsAt, "detail", s.Detail, "raw", s.Raw)
		a.svc.limitReached(s.ResetsAt, s.Detail)
		return
	}
	a.svc.settings.Logger.Info("run: runtime status", "run", a.run.ID().String(), "kind", string(s.Kind), "detail", s.Detail)
}

func (a *actor) exited(e Exited) bool {
	if a.ending != notEnding {
		a.allAnswered()
		return false
	}
	now := a.svc.env.Now()
	switch a.run.State() {
	case domain.RunStateStarting:
		a.do(a.run.StartFailed(domain.ProcessExit{Code: e.Code}, now))
	case domain.RunStateResuming:
		a.do(a.run.Interrupted(domain.InterruptResumeFailed, now))
	case domain.RunStateLive:
		reason := domain.InterruptProcessExit
		if a.interrupting {
			reason = domain.InterruptEscalated
		}
		a.do(a.run.Interrupted(reason, now))
	}
	return true
}

func (a *actor) keepConversation() {
	if a.conversationKept || !a.run.OpensConversation() {
		return
	}
	a.conversationKept = true
	if err := a.svc.conversationHeld(a.svc.ctx, a.persona, a.run.Session()); err != nil {
		a.conversationKept = false
		a.svc.settings.Logger.Error("run: could not keep the persona's conversation", "run", a.runID.String(), "error", err)
	}
}
