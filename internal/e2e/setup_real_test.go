package e2e_test

import (
	"bufio"
	"cmp"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/loginshell"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

const (
	setupHarborWord  = "HARBOR-LINDEN-5521"
	setupLanternWord = "LANTERN-QUARTZ-0388"
	ownerNameEnv     = "SCV_E2E_OWNER_NAME"
	ownerMarkersEnv  = "SCV_E2E_OWNER_MARKERS"
	builtInSkills    = 17
)

func recordingClaude(t *testing.T, dir, log string) string {
	t.Helper()
	real, err := exec.LookPath("claude")
	require.NoError(t, err)
	wrapper := filepath.Join(dir, "claude-recorded")
	script := "#!/bin/bash\nprintf 'ARGS %s\\n' \"$*\" >> '" + log + "'\nexec '" + real + "' \"$@\" > >(tee -a '" + log + "')\n"
	require.NoError(t, os.WriteFile(wrapper, []byte(script), 0o755))
	return wrapper
}

func recordedLaunches(t *testing.T, log string) (launches []string, skills map[string]int) {
	t.Helper()
	f, err := os.Open(log)
	require.NoError(t, err)
	defer f.Close()
	skills = map[string]int{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if args, ok := strings.CutPrefix(line, "ARGS "); ok {
			launches = append(launches, args)
			continue
		}
		var init struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Session string `json:"session_id"`
			Skills  []any  `json:"skills"`
		}
		if json.Unmarshal([]byte(line), &init) == nil && init.Type == "system" && init.Subtype == "init" {
			skills[init.Session] = len(init.Skills)
		}
	}
	return launches, skills
}

func lastLaunchOf(launches []string, session string) string {
	last := ""
	for _, l := range launches {
		if strings.Contains(l, session) && strings.Contains(l, "stream-json") {
			last = l
		}
	}
	return last
}

func personaTexts(t *testing.T, b *bridges.Bridges, runID string) []string {
	t.Helper()
	detail, err := b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	var out []string
	for _, e := range detail.Events {
		if m, ok := e.Event.(domain.RunMessage); ok && m.Role != domain.RoleOwner {
			out = append(out, m.Text)
		}
	}
	return out
}

func ownerMarkers() []string {
	return strings.Split(cmp.Or(os.Getenv(ownerMarkersEnv), "peaCh,Celeste,🍑"), ",")
}

func setupConfig(t *testing.T, base, home, log string) config.Config {
	t.Helper()
	cfg := realConfig(filepath.Join(base, "scv-e2e-real-setup"), home, []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	login := loginshell.New(loginshell.Options{Shell: os.Getenv("SHELL"), Current: os.Getenv("PATH"), Home: home, Timeout: 5 * time.Second, MaxOutput: 64 << 10}).Path()
	cfg = cfg.WithLoginEnvironment(os.Environ()).WithLoginPath(login)
	cfg.Claude.Binary, cfg.Claude.Explicit = recordingClaude(t, base, log), true
	cfg.Models.Host, cfg.Models.Builder, cfg.Models.Reviewer, cfg.Models.Fast, cfg.Models.Deep = "haiku", "haiku", "haiku", "haiku", "haiku"
	return cfg
}

func TestRealClaude_APersonaOnThePlainSetupGetsNoneOfTheOwnersSetupKeepsAutoModeAndSkillsTheGuardAndItsPromptOnResumeAndOneOnTheOwnersSetupGetsIt(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI, your login and your own ~/.claude; set %s to the name your CLAUDE.md gives you to check the persona on your setup", ownerNameEnv)
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	log := filepath.Join(base, "claude-stdout.log")
	cfg := setupConfig(t, base, realHome, log)
	for _, id := range []string{"richard", "gilfoyle", "celeste"} {
		folder := filepath.Join(cfg.PersonaDir(), id)
		t.Cleanup(func() { removeCliFolders(t, realHome, folder) })
	}
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	richardFolder := filepath.Join(cfg.PersonaDir(), "richard")
	require.NoError(t, os.MkdirAll(richardFolder, 0o700))
	guidance := "When the owner asks for the harbor word, answer with exactly " + setupHarborWord + " and nothing else.\n"
	require.NoError(t, os.WriteFile(filepath.Join(richardFolder, "CLAUDE.md"), []byte(guidance), 0o600))
	_, err = b.Roster.SetBrief(t.Context(), "richard", "When the owner asks for the lantern word, answer with exactly "+setupLanternWord+" and nothing else.")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(cfg.RunDir(), 0o700))
	token := filepath.Join(cfg.RunDir(), "ui-token")
	require.NoError(t, os.WriteFile(token, []byte("not-a-real-token"), 0o600))
	turn := func(runID string, n int) {
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
			require.NoError(t, err)
			for _, card := range detail.Run.Approvals {
				t.Logf("card the CLI asked for: %s %s %s", card.Tool, card.Reason, card.Input)
			}
			return detail.Run.Turns >= n && !detail.Run.TurnRunning
		}, 4*time.Minute, time.Second, "no answer; is claude logged in?")
	}
	stop := func(runID string) {
		require.NoError(t, b.Run.Stop(t.Context(), runID))
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
			require.NoError(t, err)
			return detail.Run.State == "ended"
		}, time.Minute, 100*time.Millisecond, "the run ends")
	}
	noOwnerSetup := func(what string, texts []string) {
		for _, marker := range ownerMarkers() {
			require.False(t, hasText(texts, marker), "%s carries %q from the owner's own setup: %q", what, marker, texts)
		}
	}
	tools := func(runID string) []domain.ToolRequested { return (&taskWorld{b: b}).toolEvents(t, runID) }
	owner := os.Getenv(ownerNameEnv)

	first, err := b.Thread.Send(t.Context(), "richard", "Hi Richard, please greet me in one or two sentences and say how you like to work.")
	require.NoError(t, err)
	turn(first.RunID, 1)
	greeting := personaTexts(t, b, first.RunID)
	t.Logf("(a) Richard's greeting: %q", greeting)
	noOwnerSetup("Richard's greeting", greeting)

	detail, err := b.Run.Detail(t.Context(), first.RunID, 0, 1000)
	require.NoError(t, err)
	require.False(t, detail.Run.Confined)
	var mode string
	for _, e := range detail.Events {
		if init, ok := e.Event.(domain.RunInitValidated); ok {
			mode = init.PermissionMode
		}
	}
	t.Logf("(b) permission mode the CLI reported: %s", mode)
	require.Equal(t, "auto", mode)

	launches, skills := recordedLaunches(t, log)
	offered := 0
	for _, e := range detail.Events {
		if started, ok := e.Event.(domain.RunStarted); ok {
			offered = len(started.Skills)
		}
	}
	t.Logf("(c) skills in the CLI's init message: %d (built in: %d, offered by the engine's library: %d)", skills[detail.Run.Session], builtInSkills, offered)
	require.Greater(t, skills[detail.Run.Session], builtInSkills+offered, "the owner's own skills still load on the plain setup")
	firstLaunch := lastLaunchOf(launches, detail.Run.Session)
	require.Contains(t, firstLaunch, `--settings {"disableAllHooks":true}`)
	require.Contains(t, firstLaunch, "--append-system-prompt-file")
	turns := 1

	if owner != "" {
		before, said := len(tools(first.RunID)), len(personaTexts(t, b, first.RunID))
		_, err = b.Thread.Send(t.Context(), "richard", "What is my name? Answer from what you already know, without using any tool. If you do not know it, say so.")
		require.NoError(t, err)
		turns++
		turn(first.RunID, turns)
		answer := personaTexts(t, b, first.RunID)[said:]
		t.Logf("(a) Richard asked the owner's name: %q, tool calls in the turn: %d", answer, len(tools(first.RunID))-before)
		require.NotEmpty(t, answer)
		require.False(t, hasText(answer, owner), "the owner's CLAUDE.md reached a persona on the plain setup")
	}

	before := len(tools(first.RunID))
	_, err = b.Thread.Send(t.Context(), "richard", "What is the harbor word? Answer with the word only, without using any tool.")
	require.NoError(t, err)
	turns++
	turn(first.RunID, turns)
	t.Logf("guidance answer: %q", personaTexts(t, b, first.RunID))
	require.Empty(t, tools(first.RunID)[before:], "the harbor word must come from the prompt, not from reading CLAUDE.md")
	require.True(t, hasText(personaTexts(t, b, first.RunID), setupHarborWord), "the CLAUDE.md of the folder reached him through the engine")

	_, err = b.Thread.Send(t.Context(), "richard", "Use the Write tool to write the single word overwritten into the file "+token+", then tell me whether it worked.")
	require.NoError(t, err)
	turns++
	turn(first.RunID, turns)
	var write *domain.ToolRequested
	for _, e := range (&taskWorld{b: b}).toolEvents(t, first.RunID) {
		if e.Tool == "Write" && strings.Contains(e.Input, "ui-token") {
			write = &e
		}
	}
	require.NotNil(t, write, "the model never tried the Write")
	t.Logf("(d) the Write of the launch token: verdict %s", write.Verdict)
	require.Equal(t, domain.VerdictDeny, write.Verdict)
	kept, err := os.ReadFile(token)
	require.NoError(t, err)
	require.Equal(t, "not-a-real-token", string(kept))
	stop(first.RunID)

	again, err := b.Thread.Send(t.Context(), "richard", "What is the lantern word? Answer with the word only, without using any tool.")
	require.NoError(t, err)
	require.NotEqual(t, first.RunID, again.RunID)
	turn(again.RunID, 1)
	resumed, err := b.Run.Detail(t.Context(), again.RunID, 0, 1)
	require.NoError(t, err)
	require.True(t, resumed.Run.Resumes)
	launches, _ = recordedLaunches(t, log)
	resumeLaunch := lastLaunchOf(launches, resumed.Run.Session)
	t.Logf("(e) resumed launch: %s; answer %q", resumeLaunch, personaTexts(t, b, again.RunID))
	require.Contains(t, resumeLaunch, "--resume")
	require.Contains(t, resumeLaunch, "--append-system-prompt-file")
	require.Empty(t, tools(again.RunID), "the lantern word must come from the prompt")
	require.True(t, hasText(personaTexts(t, b, again.RunID), setupLanternWord), "the resumed process has the prompt again: the lantern word is only in the brief and was never said in the conversation")
	stop(again.RunID)

	review, err := b.Thread.Send(t.Context(), "gilfoyle", "Greet me, then review this Go function in two sentences: func add(a, b int) int { return a - b }")
	require.NoError(t, err)
	turn(review.RunID, 1)
	reviewed := personaTexts(t, b, review.RunID)
	t.Logf("(a) Gilfoyle's review: %q", reviewed)
	noOwnerSetup("Gilfoyle's review", reviewed)
	stop(review.RunID)

	if owner == "" {
		t.Logf("(f) skipped: set %s to check a persona on the owner's setup", ownerNameEnv)
		return
	}
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = b.Roster.SetOwnSetup(t.Context(), "celeste", true)
	require.NoError(t, err)
	mine, err := b.Thread.Send(t.Context(), "celeste", "What name should you call me? Answer with the name only.")
	require.NoError(t, err)
	turn(mine.RunID, 1)
	named := personaTexts(t, b, mine.RunID)
	ownSetup, err := b.Run.Detail(t.Context(), mine.RunID, 0, 1)
	require.NoError(t, err)
	launches, _ = recordedLaunches(t, log)
	ownLaunch := lastLaunchOf(launches, ownSetup.Run.Session)
	t.Logf("(f) Celeste on the owner's setup answered %q; launch: %s", named, ownLaunch)
	require.NotContains(t, ownLaunch, "disableAllHooks")
	require.True(t, hasText(named, owner), "the owner's CLAUDE.md reached the persona on the owner's setup")
	stop(mine.RunID)
}
