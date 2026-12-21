package httpapi

import (
	"context"
	"net/http"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

type pushSetPayload struct {
	Enabled *bool `json:"enabled"`
}

type pushFilePayload struct {
	Path string `json:"path"`
}

type pushRegisterPayload struct {
	Token  string `json:"token"`
	Remote string `json:"remote"`
	Phone  string `json:"phone"`
}

type pushSettingsDTO struct {
	ProjectID string `json:"project_id"`
	AppID     string `json:"app_id"`
	APIKey    string `json:"api_key"`
	SenderID  string `json:"sender_id"`
}

type pushDTO struct {
	Enabled   bool             `json:"enabled"`
	ProjectID string           `json:"project_id"`
	HasKey    bool             `json:"has_key"`
	Phones    int              `json:"phones"`
	Settings  *pushSettingsDTO `json:"settings"`
}

type pushTestedDTO struct {
	Sent int `json:"sent"`
}

var pushCommands = map[string]commandSpec{
	"push.set":                 spec(`{"enabled": true|false}`, bound((*Server).setPush)),
	"push.set_service_account": spec(`{"path": "the full path of the Firebase service account key file"}`, bound((*Server).setPushServiceAccount)),
	"push.set_settings":        spec(`{"path": "the full path of the app's google-services.json"}`, bound((*Server).setPushSettings)),
	"push.register":            spec(`{"token": "...", "remote": "the saved remote's id", "phone": "SHA256:..."}`, bound((*Server).registerPush)),
	"push.test":                spec(`{}`, bound((*Server).testPush)),
}

func (s *Server) setPush(ctx context.Context, p pushSetPayload) (any, error) {
	if p.Enabled == nil {
		return nil, &domain.ValidationError{Field: "enabled", Reason: "Send true or false."}
	}
	return s.pushAnswer(ctx, s.opts.Push.SetEnabled(ctx, *p.Enabled))
}

func (s *Server) setPushServiceAccount(ctx context.Context, p pushFilePayload) (any, error) {
	return s.pushAnswer(ctx, s.opts.Push.SetServiceAccountFile(ctx, p.Path))
}

func (s *Server) setPushSettings(ctx context.Context, p pushFilePayload) (any, error) {
	return s.pushAnswer(ctx, s.opts.Push.SetSettingsFile(ctx, p.Path))
}

func (s *Server) registerPush(ctx context.Context, p pushRegisterPayload) (any, error) {
	return s.pushAnswer(ctx, s.opts.Push.Register(ctx, push.Registration{Token: p.Token, Remote: p.Remote, Phone: p.Phone}))
}

func (s *Server) testPush(ctx context.Context, _ struct{}) (any, error) {
	sent, err := s.opts.Push.Test(context.WithoutCancel(ctx))
	if err != nil {
		return nil, err
	}
	return pushTestedDTO{Sent: sent}, nil
}

func (s *Server) pushAnswer(ctx context.Context, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	snapshot, err := s.opts.Push.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return toPushDTO(snapshot), nil
}

func (s *Server) pushSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.opts.Push.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPushDTO(snapshot))
}

func toPushDTO(s push.Snapshot) pushDTO {
	out := pushDTO{Enabled: s.Enabled, ProjectID: s.ProjectID, HasKey: s.HasKey, Phones: s.Phones}
	if s.Settings != nil {
		out.Settings = &pushSettingsDTO{ProjectID: s.Settings.ProjectID, AppID: s.Settings.AppID, APIKey: s.Settings.APIKey, SenderID: s.Settings.SenderID}
	}
	return out
}
