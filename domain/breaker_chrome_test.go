package domain_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	chromeComputer = "mcp__claude-in-chrome__computer"
	chromeBatch    = "mcp__claude-in-chrome__browser_batch"
	screenshot     = `{"action":"screenshot","tabId":7}`
)

func (s *script) call(tool, input string) domain.BreakerTrip {
	s.next++
	s.last = fmt.Sprint("toolu_", s.next)
	trip := s.feed(domain.ToolRequested{ToolUseID: s.last, Tool: tool, Input: input, InputHash: input, Verdict: domain.VerdictAllow, Tier: domain.TierT0})
	s.finish(false)
	return trip
}

func clickAt(x int) string {
	return fmt.Sprintf(`{"action":"left_click","coordinate":[%d,200],"tabId":7}`, x)
}

func batchOf(inputs ...string) string {
	calls := make([]string, 0, len(inputs))
	for _, input := range inputs {
		calls = append(calls, `{"name":"computer","input":`+input+`}`)
	}
	return `{"actions":[` + strings.Join(calls, ",") + `]}`
}

func TestBreakerWatch_LookingAfterEveryDifferentActionNeverTrips(t *testing.T) {
	looks := map[string][2]string{
		"screenshot":  {chromeComputer, screenshot},
		"zoom":        {chromeComputer, `{"action":"zoom","region":[0,0,10,10],"tabId":7}`},
		"wait":        {chromeComputer, `{"action":"wait","duration":2,"tabId":7}`},
		"hover":       {chromeComputer, `{"action":"hover","coordinate":[1,2],"tabId":7}`},
		"read page":   {"mcp__claude-in-chrome__read_page", `{"tabId":7}`},
		"find":        {"mcp__claude-in-chrome__find", `{"query":"Save","tabId":7}`},
		"page text":   {"mcp__claude-in-chrome__get_page_text", `{"tabId":7}`},
		"tabs":        {"mcp__claude-in-chrome__tabs_context_mcp", `{}`},
		"console":     {"mcp__claude-in-chrome__read_console_messages", `{"tabId":7}`},
		"network":     {"mcp__claude-in-chrome__read_network_requests", `{"tabId":7}`},
		"browsers":    {"mcp__claude-in-chrome__list_connected_browsers", `{}`},
		"look batch":  {chromeBatch, batchOf(screenshot, `{"action":"wait","duration":1,"tabId":7}`)},
		"named batch": {chromeBatch, `{"actions":[{"name":"read_page","input":{"tabId":7}},{"name":"get_page_text","input":{"tabId":7}}]}`},
	}
	for name, look := range looks {
		for _, rounds := range []int{8, 30} {
			t.Run(fmt.Sprint(name, " ", rounds), func(t *testing.T) {
				s := newScript(t)
				for i := range rounds {
					s.call(chromeComputer, clickAt(i))
					s.call(look[0], look[1])
				}

				require.False(t, s.anyTripped())
			})
		}
	}
}

func TestBreakerWatch_AnActionInsideABatchOrOfAnotherChromeToolClearsTheLooks(t *testing.T) {
	for name, act := range map[string]func(int) (string, string){
		"batch": func(i int) (string, string) { return chromeBatch, batchOf(screenshot, clickAt(i)) },
		"navigate": func(i int) (string, string) {
			return "mcp__claude-in-chrome__navigate", fmt.Sprintf(`{"url":"https://example.test/%d","tabId":7}`, i)
		},
		"clipped navigate": func(i int) (string, string) {
			return "mcp__claude-in-chrome__navigate", fmt.Sprintf(`{"url":"https://example.test/%d…`, i)
		},
		"scroll": func(i int) (string, string) {
			return chromeComputer, fmt.Sprintf(`{"action":"scroll","coordinate":[%d,1],"tabId":7}`, i)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScript(t)
			for i := range 30 {
				s.call(act(i))
				s.call(chromeComputer, screenshot)
			}

			require.False(t, s.anyTripped())
		})
	}
}

func TestBreakerWatch_ChromeCallsGetTheReadingThresholds(t *testing.T) {
	for name, call := range map[string][2]string{
		"click":      {chromeComputer, clickAt(1)},
		"screenshot": {chromeComputer, screenshot},
		"key":        {chromeComputer, `{"action":"key","text":"Page_Down","tabId":7}`},
		"javascript": {"mcp__claude-in-chrome__javascript_tool", `{"action":"javascript_exec","text":"1","tabId":7}`},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScript(t)
			var trips []domain.BreakerTrip
			for range 24 {
				trips = append(trips, s.call(call[0], call[1]))
			}

			for i, trip := range trips[:14] {
				require.False(t, trip.Tripped(), "call %d", i+1)
			}
			require.Equal(t, domain.BreakerSteer, trips[14].Action)
			require.Equal(t, domain.BreakerSteer, trips[22].Action)
			require.Equal(t, domain.BreakerStop, trips[23].Action)
		})
	}
}

func TestBreakerWatch_AnActingCallKeepsItsOwnCountWhateverComesBetween(t *testing.T) {
	s := newScript(t)
	var last domain.BreakerTrip
	for i := range 24 {
		last = s.call(chromeComputer, clickAt(1))
		s.call(chromeComputer, screenshot)
		s.call("mcp__claude-in-chrome__navigate", fmt.Sprint(i))
	}

	require.Equal(t, domain.BreakerStop, last.Action)
}

func TestBreakerWatch_AnUnreadableChromeInputClearsNothing(t *testing.T) {
	for name, doubt := range map[string][2]string{
		"clipped computer": {chromeComputer, `{"action":"type","text":"aaaa…`},
		"clipped batch":    {chromeBatch, `{"actions":[{"name":"navigate","input":{"url":"…`},
		"empty":            {chromeComputer, ``},
		"no action":        {chromeComputer, `{}`},
		"empty batch":      {chromeBatch, `{"actions":[]}`},
		"nameless call":    {chromeBatch, `{"actions":[{}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScript(t)
			for range 23 {
				s.call(chromeComputer, screenshot)
			}
			s.call(doubt[0], doubt[1])

			require.Equal(t, domain.BreakerStop, s.call(chromeComputer, screenshot).Action)
		})
	}
}

func TestBreakerWatch_AChromeActionClearsNoCountOutsideChrome(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.call("Bash", `{"command":"go test"}`)
		s.call(chromeComputer, clickAt(1))
	}

	require.Equal(t, domain.BreakerSteer, s.call("Bash", `{"command":"go test"}`).Action)
}

func TestBreakerWatch_AnEditClearsChromeCountsToo(t *testing.T) {
	s := newScript(t)
	for range 23 {
		s.call(chromeComputer, screenshot)
		s.call(chromeComputer, clickAt(1))
	}
	s.call("Edit", "a.go")

	require.False(t, s.call(chromeComputer, clickAt(1)).Tripped())
}
