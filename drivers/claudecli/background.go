package claudecli

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type unread int

const (
	unreadNone unread = iota
	unreadSent
	unreadHanded
)

func (s *session) noteRead(l line) {
	if l.Parent != "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case l.Type == "user" && s.unread == unreadSent:
		s.unread = unreadHanded
	case l.Type == "assistant" && s.unread == unreadHanded:
		s.unread = unreadNone
	}
}

func (s *session) foregroundStarted(raw []byte) {
	var started taskStartedLine
	if json.Unmarshal(raw, &started) != nil || started.Backgrounded {
		return
	}
	s.mu.Lock()
	waiting := s.unread != unreadNone
	s.mu.Unlock()
	if waiting {
		s.freeForeground()
	}
}

func (s *session) freeForeground() {
	go func() {
		if _, err := s.ctl.request(s.ctx, map[string]any{"subtype": "background_tasks"}, interruptAck); err != nil && s.ctx.Err() == nil {
			s.log.Warn("claude: a running command could not be moved to the background, the message waits for it", "run", s.spec.ID, "error", err)
		}
	}()
}

func (s *session) StopBackground(ctx context.Context, id string) error {
	if _, err := s.ctl.request(ctx, map[string]any{"subtype": "stop_task", "task_id": id}, interruptAck); err != nil {
		return fmt.Errorf("%w: it could not be stopped: %v", domain.ErrConflict, err)
	}
	return nil
}
