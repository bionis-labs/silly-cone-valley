package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type cardShape struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Tier   string `json:"tier"`
	Reason string `json:"reason"`
}

type cardsDesk struct {
	Runs []struct {
		Approvals []cardShape `json:"approvals"`
	} `json:"runs"`
}

func (h *harness) cards(t *testing.T) []cardShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var all []cardShape
	for _, r := range decode[cardsDesk](t, resp).Runs {
		all = append(all, r.Approvals...)
	}
	return all
}

func (h *harness) askFor(t *testing.T, session *stubSession, toolUse, tool, input string) {
	t.Helper()
	go func() {
		_, _ = session.controller.Approve(t.Context(), run.ToolRequest{SessionID: session.id, ToolUseID: toolUse, Tool: tool, Input: []byte(input)})
	}()
}

func TestDesk_AnApprovalCarriesTheKindOfRequestItIs(t *testing.T) {
	h := start(t)
	h.login(t)
	started := h.startRun(t, "erlich")
	session := h.rt.last()
	session.events <- run.SessionStarted{SessionID: started.ID, Tools: []string{"Read", "Bash"}, PermissionMode: "default"}
	eventually.Until(t, func() bool { return h.desk(t).Runs[0].State == "live" }, 5e9, 5e6)
	h.askFor(t, session, "toolu_read", "Read", `{"file_path":"/srv/outside"}`)
	h.askFor(t, session, "toolu_rm", "Bash", `{"command":"rm -rf build"}`)
	eventually.Until(t, func() bool { return len(h.cards(t)) == 2 }, 5e9, 5e6)

	got := map[string]string{}
	for _, c := range h.cards(t) {
		got[c.Tool+"/"+c.Tier] = c.Reason
	}

	require.Equal(t, map[string]string{"Read/T2": "runtime_ask", "Bash/T2": "runtime_ask"}, got)
}
