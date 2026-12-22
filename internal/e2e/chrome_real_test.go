package e2e_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json/v2"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const (
	realChromeGate   = "SCV_REAL_CHROME"
	chromePrefix     = "mcp__claude-in-chrome__"
	chromeNotThere   = "Browser extension is not connected"
	chromePersona    = "dinesh"
	chromeTurnLimit  = 5 * time.Minute
	chromePrintLimit = 400
)

type chromePage struct {
	url  string
	word string
	mu   sync.Mutex
	hits []string
}

func (p *chromePage) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.hits)
}

func serveChromePage(t *testing.T) *chromePage {
	t.Helper()
	p := &chromePage{word: strings.ToLower(rand.Text()[:10])}
	codes := make([]string, 0, len(p.word))
	for _, r := range p.word {
		codes = append(codes, fmt.Sprint(int(r)))
	}
	body := `<!doctype html><meta charset="utf-8"><title>Silly-Cone Valley Chrome check</title>
<h1>Chrome check</h1><p>Code word: <strong id="word"></strong></p><button id="bell">Ring the bell</button><p id="state"></p>
<script>
document.getElementById("word").textContent = String.fromCharCode(` + strings.Join(codes, ",") + `);
fetch("/loaded");
document.getElementById("bell").addEventListener("click", () => { document.getElementById("state").textContent = "The bell rang."; fetch("/clicked"); });
</script>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.hits = append(p.hits, r.URL.Path)
		p.mu.Unlock()
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(server.Close)
	p.url = server.URL + "/"
	return p
}

type chromeCall struct {
	id      string
	tool    string
	done    bool
	isError bool
	preview string
}

type chromeRecord struct {
	announced []string
	calls     []chromeCall
	replies   []string
	cards     []string
}

func (r chromeRecord) lastReply() string {
	if len(r.replies) == 0 {
		return ""
	}
	return r.replies[len(r.replies)-1]
}

func (r chromeRecord) chromeCalls() []string {
	var out []string
	for _, c := range r.calls {
		if strings.HasPrefix(c.tool, chromePrefix) {
			out = append(out, c.tool)
		}
	}
	return out
}

func (r chromeRecord) announcedChrome() []string {
	return slices.DeleteFunc(slices.Clone(r.announced), func(tool string) bool { return !strings.HasPrefix(tool, chromePrefix) })
}

func usesExtension(tool string) bool {
	needsNone := []string{chromePrefix + "list_connected_browsers", chromePrefix + "select_browser", chromePrefix + "switch_browser"}
	return strings.HasPrefix(tool, chromePrefix) && !slices.Contains(needsNone, tool)
}

func (r chromeRecord) extensionWasNotConnected() bool {
	for _, c := range slices.Backward(r.calls) {
		if c.done && usesExtension(c.tool) {
			return strings.Contains(c.preview, chromeNotThere)
		}
	}
	return false
}

func (r chromeRecord) chromeDidWork() bool {
	return slices.ContainsFunc(r.calls, func(c chromeCall) bool {
		return c.done && !c.isError && usesExtension(c.tool) && !strings.Contains(c.preview, chromeNotThere)
	})
}

func (r chromeRecord) notRun(requests []string) bool {
	return len(requests) == 0 && r.extensionWasNotConnected()
}

func (r chromeRecord) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "chrome tools announced: %d %v\ntool calls:\n", len(r.announcedChrome()), r.announcedChrome())
	for _, c := range r.calls {
		fmt.Fprintf(&b, "  %s", c.tool)
		if c.isError || strings.Contains(c.preview, chromeNotThere) {
			fmt.Fprintf(&b, " ERROR %.*q", chromePrintLimit, c.preview)
		}
		if !c.done {
			b.WriteString(" (never completed)")
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "approval cards: %v\nlast reply: %q", r.cards, r.lastReply())
	return b.String()
}

func recordOf(t *testing.T, snapshot []byte) chromeRecord {
	t.Helper()
	var page struct {
		Events []struct {
			Type string `json:"type"`
			Data struct {
				Tools     []string `json:"tools"`
				Tool      string   `json:"tool"`
				ToolUseID string   `json:"tool_use_id"`
				IsError   bool     `json:"is_error"`
				Preview   string   `json:"preview"`
				Role      string   `json:"role"`
				Text      string   `json:"text"`
			} `json:"data"`
		} `json:"events"`
	}
	require.NoError(t, json.Unmarshal(snapshot, &page))
	var r chromeRecord
	for _, ev := range page.Events {
		switch ev.Type {
		case "run.init.validated":
			r.announced = ev.Data.Tools
		case "tool.requested":
			r.calls = append(r.calls, chromeCall{id: ev.Data.ToolUseID, tool: ev.Data.Tool})
		case "tool.completed":
			if at := slices.IndexFunc(r.calls, func(c chromeCall) bool { return c.id == ev.Data.ToolUseID }); at >= 0 {
				r.calls[at].done, r.calls[at].isError, r.calls[at].preview = true, ev.Data.IsError, ev.Data.Preview
			}
		case "approval.opened":
			r.cards = append(r.cards, ev.Data.Tool)
		case "run.message":
			if ev.Data.Role == "assistant" {
				r.replies = append(r.replies, ev.Data.Text)
			}
		}
	}
	return r
}

func startChromeEngine(t *testing.T, everyone string) *engine {
	t.Helper()
	if os.Getenv(realCLIGate) != "1" || os.Getenv(realChromeGate) != "1" {
		t.Skipf("set %s=1 and %s=1 to run against the real claude CLI, your login and your own Chrome", realCLIGate, realChromeGate)
	}
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-chrome")
	persona := filepath.Join(config.Defaults(root, realHome).PersonaDir(), chromePersona)
	t.Cleanup(func() { removeCliFolders(t, realHome, persona) })
	e := startEngineWith(t, root, realHome, []string{
		"USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME"), "SHELL=" + os.Getenv("SHELL"), "TMPDIR=" + os.Getenv("TMPDIR"),
		"SCV_CHROME=" + everyone, "SCV_MODEL_BUILDER=sonnet", "SCV_LOG_LEVEL=info",
	})
	t.Cleanup(func() {
		if !e.done.Load() {
			require.NoError(t, e.terminate())
		}
	})
	return e
}

func (e *engine) chromeTurn(prompt string) chromeRecord {
	e.t.Helper()
	id := e.startRun(chromePersona, prompt)
	path := "/api/v1/snapshot/run/" + id + "?limit=1000"
	e.t.Cleanup(func() {
		if e.t.Failed() {
			e.t.Log(recordOf(e.t, []byte(e.peek(path))))
		}
	})
	eventually.Until(e.t, func() bool {
		r := e.runOf(id)
		return len(r.Approvals) > 0 || r.Turns >= 1 && !r.Running
	}, chromeTurnLimit, time.Second, "the turn does not finish; is claude logged in?")
	status, body := e.do(http.MethodGet, path, "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	return recordOf(e.t, body)
}

func TestChromeRecord_OnlyAnUnreachedPageIsNotRunAndDeniedCallsAreNotChromeWork(t *testing.T) {
	t.Parallel()
	navigated := chromeCall{tool: chromePrefix + "navigate", done: true, preview: "Navigated"}
	denied := chromeCall{tool: chromePrefix + "navigate", done: true, isError: true, preview: "denied"}
	dropped := chromeCall{tool: chromePrefix + "tabs_close_mcp", done: true, preview: chromeNotThere}
	listed := chromeCall{tool: chromePrefix + "list_connected_browsers", done: true, preview: "[]"}
	never := chromeRecord{calls: []chromeCall{dropped, listed}}
	later := chromeRecord{calls: []chromeCall{navigated, dropped}}
	refused := chromeRecord{calls: []chromeCall{denied, listed, {tool: "Bash", done: true}}}

	require.True(t, never.notRun(nil))
	require.False(t, never.chromeDidWork())
	require.False(t, later.notRun([]string{"/", "/loaded", "/clicked"}))
	require.True(t, later.chromeDidWork())
	require.False(t, refused.notRun(nil))
	require.False(t, refused.chromeDidWork())
}

func TestRealClaude_APersonaWithChromeOnOpensAPageAndSharesItsScreenshot(t *testing.T) {
	e := startChromeEngine(t, "off")
	page := serveChromePage(t)
	e.ok("persona.set_chrome", `{"persona_id":"`+chromePersona+`","chrome":"on"}`)

	record := e.chromeTurn("Use your claude-in-chrome tools. Open " + page.url + " in a new tab of your own and read the code word on the page. " +
		"Click the button labelled \"Ring the bell\". Take a screenshot of the page and save it to disk, copy that file into your current folder, " +
		"share the copy with owner_share under the title \"Chrome check\", then delete the copy. Close the tab you opened. " +
		"Reply with the code word and nothing else. If a tool says the browser extension is not connected, say so and stop.")

	require.Empty(t, record.cards, "an approval card opened")
	require.NotEmpty(t, record.announcedChrome(), "the CLI's start list names no Chrome tool although Chrome is on, so the Off test proves nothing from it")
	if record.notRun(page.requests()) {
		t.Skip("not run: the Chrome extension is not connected")
	}
	require.True(t, record.chromeDidWork(), "no Chrome call that needs the extension succeeded")
	require.Contains(t, page.requests(), "/loaded", "the page was never loaded")
	require.Contains(t, page.requests(), "/clicked", "the click never arrived")
	require.Contains(t, strings.ToLower(record.lastReply()), page.word)
	var listed walkedShares
	e.get("/api/v1/snapshot/shares?persona="+chromePersona, &listed)
	require.Len(t, listed.Shares, 1)
	require.Len(t, listed.Shares[0].Files, 1)
	file := listed.Shares[0].Files[0]
	require.Equal(t, "image", file.Kind)
	status, data := e.do(http.MethodGet, file.URL, "", false)
	require.Equal(t, http.StatusOK, status)
	shot, format, err := image.Decode(bytes.NewReader(data))
	require.NoError(t, err, "the shared file is not a real image")
	t.Logf("shared a %s of %v, %d bytes; chrome calls: %v", format, shot.Bounds().Size(), len(data), record.chromeCalls())
}

func TestRealClaude_APersonaWithChromeOffHasNoChromeTools(t *testing.T) {
	e := startChromeEngine(t, "on")
	page := serveChromePage(t)
	e.ok("persona.set_chrome", `{"persona_id":"`+chromePersona+`","chrome":"off"}`)

	record := e.chromeTurn("List the names of your tools that have \"chrome\" in them, one per line, or reply with the word none. " +
		"Only if one of them starts with " + chromePrefix + ", use it to open " + page.url + " and then close that tab. Otherwise call no tool at all.")

	require.Empty(t, record.cards, "an approval card opened")
	require.True(t, slices.Contains(record.announced, "Bash"), "the CLI reported no tool list at start")
	require.Empty(t, record.announcedChrome(), "the CLI was started with Chrome tools although the persona is Off")
	require.Empty(t, record.chromeCalls())
	require.Empty(t, page.requests(), "the page was loaded")
	require.NotEmpty(t, record.replies)
	require.NotContains(t, record.lastReply(), chromePrefix+"navigate", "the persona lists a Chrome tool")
	t.Logf("reply: %q", record.lastReply())
}
