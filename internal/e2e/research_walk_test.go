package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const researchOnlyBrief = "A research-only goal: compare the libraries and the limits."

type researchBoard struct {
	Tasks []struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Record  string `json:"record"`
		State   string `json:"state"`
		Persona string `json:"persona_id"`
		Run     string `json:"run_id"`
		Goal    string `json:"goal_id"`
		Title   string `json:"title"`
	} `json:"tasks"`
}

type researchListing struct {
	Counts  map[string]int `json:"counts"`
	Records []struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Title  string `json:"title"`
		Author string `json:"author"`
		Item   string `json:"item"`
	} `json:"records"`
}

type researchRecordPage struct {
	Record struct {
		ID        string `json:"id"`
		Author    string `json:"author"`
		Item      string `json:"item"`
		Untrusted bool   `json:"untrusted"`
		Status    string `json:"status"`
	} `json:"record"`
	Body    string `json:"body"`
	History []struct {
		Author  string `json:"author"`
		Subject string `json:"subject"`
	} `json:"history"`
}

type researchWorld struct {
	*taskWorld
	a        *api
	ghDir    string
	argsFile string
	laurie   domain.SessionID
	gilfoyl  domain.SessionID
}

func newResearchWorld(t *testing.T) *researchWorld {
	t.Helper()
	rw := newBareResearchWorld(t, nil)
	rw.laurie, rw.gilfoyl = talkTo(t, rw.taskWorld, "laurie"), talkTo(t, rw.taskWorld, "gilfoyle")
	return rw
}

func newBareResearchWorld(t *testing.T, tune func(*config.Config), env ...string) *researchWorld {
	t.Helper()
	return newScenarioWorld(t, "research", tune, nil, env...)
}

func newScenarioWorld(t *testing.T, scenario string, tune func(*config.Config), opts []bridges.Option, env ...string) *researchWorld {
	t.Helper()
	ghDir := t.TempDir()
	writeFile(t, ghDir, "gh", recordingGH)
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	argsFile := filepath.Join(t.TempDir(), "args.jsonl")
	w := newTaskWorldOpts(t, true, tune, opts, append([]string{"SCV_FAKE_CLAUDE=" + scenario, "SCV_FAKE_ARGS_FILE=" + argsFile, "PATH=" + ghDir + string(os.PathListSeparator) + os.Getenv("PATH")}, env...)...)
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")
	return &researchWorld{taskWorld: w, a: serveAPI(t, w), ghDir: ghDir, argsFile: argsFile}
}

func (rw *researchWorld) board(t *testing.T) researchBoard {
	t.Helper()
	var board researchBoard
	rw.a.get("/api/v1/snapshot/board", &board)
	return board
}

func (rw *researchWorld) goalTasks(t *testing.T, goalID string) map[string]string {
	t.Helper()
	var page kindedGoalPage
	rw.a.get("/api/v1/snapshot/goal/"+goalID, &page)
	ids := map[string]string{}
	for _, tk := range page.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	return ids
}

func (rw *researchWorld) findRun(t *testing.T, id string) (run.RunView, bool) {
	t.Helper()
	every, err := everyRun(t, rw.b.Run)
	require.NoError(t, err)
	for _, r := range every.Runs {
		if r.ID == id {
			return r, true
		}
	}
	return run.RunView{}, false
}

func (rw *researchWorld) runOf(t *testing.T, id string) run.RunView {
	t.Helper()
	found, ok := rw.findRun(t, id)
	if !ok {
		require.FailNow(t, "no such run", id)
	}
	return found
}

func (rw *researchWorld) conversationOf(t *testing.T, persona string) domain.SessionID {
	t.Helper()
	p, err := rw.store.Get(t.Context(), domain.PersonaID(persona))
	require.NoError(t, err)
	return p.Conversation()
}

func (rw *researchWorld) records(t *testing.T) researchListing {
	t.Helper()
	var listing researchListing
	rw.a.get("/api/v1/snapshot/records?type=research", &listing)
	return listing
}

func (rw *researchWorld) recordOf(t *testing.T, id string) researchRecordPage {
	t.Helper()
	var page researchRecordPage
	rw.a.get("/api/v1/snapshot/record/"+id, &page)
	return page
}

func (rw *researchWorld) submitBrief(t *testing.T, brief string) apiGoal {
	t.Helper()
	var out struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rw.a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":%q}`, rw.project, brief)), &out))
	return out.Result
}

func TestResearchWalk_AMixedGoalPublishesItsResearchToRecordsAndShipsItsCodeAndAnAllResearchGoalEndsWithNoPush(t *testing.T) {
	t.Parallel()
	rw := newResearchWorld(t)
	a := rw.a
	laurieBefore, gilfoyleBefore := rw.threadOf(t, "laurie"), rw.threadOf(t, "gilfoyle")

	mixed := a.submit(rw.taskWorld)
	proposed := a.awaitGoal(mixed.ID, "proposed")
	require.Equal(t, []string{"survey", "limiter"}, planKeys(proposed.Goal), "step 1: the host planned a research task and a code task")
	var plan kindedGoalPage
	a.get("/api/v1/snapshot/goal/"+mixed.ID, &plan)
	require.Equal(t, "research", plan.Goal.Plan.Items[0].Kind)
	require.Equal(t, "researcher", plan.Goal.Plan.Items[0].Role)
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, mixed.ID))
	ready := a.awaitGoal(mixed.ID, "ready_to_ship")

	ids := rw.goalTasks(t, mixed.ID)
	survey, limiter := domain.TaskID(ids["survey"]), domain.TaskID(ids["limiter"])
	tl := rw.timelineOf(t, mixed.ID, ids)
	var surveyTask struct {
		ID, Kind, Record, State, Persona, Run string
	}
	for _, tk := range rw.board(t).Tasks {
		if tk.ID == survey.String() {
			surveyTask.ID, surveyTask.Kind, surveyTask.Record, surveyTask.State, surveyTask.Persona, surveyTask.Run = tk.ID, tk.Kind, tk.Record, tk.State, tk.Persona, tk.Run
		}
	}
	require.Equal(t, 2, ready.Goal.Total)

	t.Run("the research task is done, by Laurie, and has a record", func(t *testing.T) {
		require.Equal(t, "research", surveyTask.Kind)
		require.Equal(t, "done", surveyTask.State)
		require.Equal(t, "laurie", surveyTask.Persona)
		require.True(t, strings.HasPrefix(surveyTask.Record, "research/"), surveyTask.Record)
		require.Zero(t, tl.mergedSeq("survey"), "a research task is published and never merged")
	})

	t.Run("the first report was refused for an observed claim with nothing opened and the corrected one passed, in the same run", func(t *testing.T) {
		started := tl.started("survey")
		require.Len(t, started, 1, "one attempt: a refusal costs none")
		texts, _ := rw.runTexts(t, started[0].RunID.String())
		require.True(t, hasText(texts, "research_submit rejected: the report has 1 problem"), "%v", texts)
		require.True(t, hasText(texts, "this task has opened no source yet, so no claim can be observed"))
		require.True(t, hasText(texts, "research_submit accepted: Submitted commit"))
		require.True(t, hasText(texts, "[scv-research]"), "the run got the research prompt")
	})

	t.Run("the research run is a regular session of its own, and the research review has no subagent while the code review has one", func(t *testing.T) {
		raw, err := os.ReadFile(rw.argsFile)
		require.NoError(t, err)
		var launches [][]string
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var args []string
			require.NoError(t, json.Unmarshal([]byte(line), &args))
			launches = append(launches, args)
		}
		researchRun := rw.runOf(t, tl.started("survey")[0].RunID.String())
		research := invocationFor(launches, researchRun.Session)
		require.NotNil(t, research, "the research process was recorded")
		require.NotContains(t, research, "--tools", "the regular session keeps the owner's tools")
		require.Contains(t, research, "--mcp-config")
		require.NotContains(t, research, "--resume", "a session of its own and not a resume of Laurie's conversation")
		require.NotContains(t, research, "--agents")
		var researchReview, codeReview []string
		for _, r := range rw.reviewerRuns(t) {
			texts, _ := rw.runTexts(t, r.ID)
			var args []string
			for _, launch := range launches {
				if slices.Contains(launch, r.Session) {
					args = launch
				}
			}
			switch {
			case hasText(texts, "you are reading a report"):
				researchReview = args
			case hasText(texts, "[scv-review]"):
				codeReview = args
			}
		}
		require.NotNil(t, researchReview)
		require.NotContains(t, researchReview, "--agents", "the research review has no subagent to hand a pass to")
		require.NotNil(t, codeReview)
		require.Contains(t, codeReview, "--agents")
	})

	t.Run("the research run has the research tools of the gateway, its other tools are left to the owner's own rules, and nothing became a card", func(t *testing.T) {
		runID := tl.started("survey")[0].RunID.String()
		_, tools := rw.runTexts(t, runID)
		require.Equal(t, []string{"mcp__scv__colleague_answer", "mcp__scv__colleague_ask", "mcp__scv__knowledge_retire", "mcp__scv__knowledge_save", "mcp__scv__owner_ask", "mcp__scv__owner_ask_withdraw", "mcp__scv__owner_share", "mcp__scv__research_submit", "mcp__scv__task_progress", "mcp__scv__web_fetch", "mcp__scv__work_block", "mcp__scv__work_note"}, gatewayTools(tools))
		require.False(t, rw.runOf(t, runID).Confined)
		detail, err := rw.b.Run.Detail(t.Context(), runID, 0, 1000)
		require.NoError(t, err)
		verdicts := map[string]string{}
		for _, e := range detail.Events {
			if ev, ok := e.Event.(domain.ToolRequested); ok {
				verdicts[ev.Tool] = string(ev.Verdict) + " " + ev.Tier.String()
			}
		}
		for _, tool := range []string{"Bash", "Read", "Write", "WebFetch"} {
			require.Equal(t, "left_to_runtime T0", verdicts[tool], tool)
		}
		require.Empty(t, detail.Run.Approvals)
		require.NoFileExists(t, filepath.Join(repositoryOfTask(t, rw.store, survey).String(), "pwned.txt"))
	})

	t.Run("the report branch, kept at the report ref once the task is done, holds the engine's empty commit and Laurie's report and nothing else", func(t *testing.T) {
		repository := repositoryOfTask(t, rw.store, survey).String()
		report := domain.ReportRef(survey)
		log := shell(t, repository, "git", "log", "--format=%an|%cn|%s", "--reverse", report)
		require.Equal(t, []string{"Silly-Cone Valley|Silly-Cone Valley|research: start", "Laurie|Silly-Cone Valley|research: Survey rate-limiting algorithms"}, strings.Split(log, "\n"))
		tip := shell(t, repository, "git", "rev-parse", report)
		require.Equal(t, domain.ResearchReportFile, shell(t, repository, "git", "ls-tree", "-r", "--name-only", tip))
		require.NotContains(t, shell(t, repository, "git", "for-each-ref", "--format=%(refname)"), "refs/heads/scv/"+survey.String(), "the branch itself is gone")
	})

	t.Run("it was checked and reviewed as research", func(t *testing.T) {
		require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "artifact": "pass", "review": "pass"}, gateVerdicts(t, rw.taskWorld, survey))
		receipts, err := rw.store.Receipts(t.Context(), survey)
		require.NoError(t, err)
		var categories []string
		for _, r := range receipts {
			switch r.Gate().String() {
			case "review":
				for _, c := range r.Review().Results() {
					categories = append(categories, c.Category)
				}
			case "artifact":
				require.Equal(t, "3 claims and 2 sources checked", r.Evidence()[0].Summary)
			}
		}
		require.Equal(t, []string{"sources", "labels", "question", "scope"}, categories)
	})

	t.Run("the research review was a fresh detached regular session with the review tools, and no conversation changed", func(t *testing.T) {
		var researchReview, codeReview *run.RunView
		for _, r := range rw.reviewerRuns(t) {
			texts, _ := rw.runTexts(t, r.ID)
			switch {
			case hasText(texts, "you are reading a report"):
				researchReview = &r
			case hasText(texts, "[scv-review]"):
				codeReview = &r
			}
		}
		require.NotNil(t, researchReview)
		require.NotNil(t, codeReview)
		require.True(t, researchReview.Detached)
		require.False(t, researchReview.Resumes)
		require.NotEqual(t, rw.gilfoyl.String(), researchReview.Session)
		_, tools := rw.runTexts(t, researchReview.ID)
		require.False(t, researchReview.Confined)
		require.Equal(t, []string{"mcp__scv__colleague_answer", "mcp__scv__colleague_ask", "mcp__scv__knowledge_retire", "mcp__scv__knowledge_save", "mcp__scv__owner_ask", "mcp__scv__owner_ask_withdraw", "mcp__scv__review_context", "mcp__scv__review_diff", "mcp__scv__review_verdict", "mcp__scv__web_fetch"}, gatewayTools(tools), "web_fetch is the spot check's reader of the sources the research opened")
		require.False(t, codeReview.Detached)
		require.Equal(t, rw.gilfoyl.String(), codeReview.Session, "the code review is the reviewer's one conversation")
		require.Equal(t, rw.gilfoyl, rw.conversationOf(t, "gilfoyle"))
		require.Equal(t, rw.laurie, rw.conversationOf(t, "laurie"))
	})

	t.Run("Laurie's research run was detached and opened a session of its own", func(t *testing.T) {
		r := rw.runOf(t, tl.started("survey")[0].RunID.String())
		require.True(t, r.Detached)
		require.False(t, r.Resumes)
		require.NotEqual(t, rw.laurie.String(), r.Session)
		require.Equal(t, domain.PersonaID("laurie"), domain.PersonaID(r.PersonaID))
	})

	t.Run("the record is in the vault, by Laurie, for the task, untrusted, and exactly the file she handed in", func(t *testing.T) {
		listing := rw.records(t)
		require.Equal(t, 1, listing.Counts["research"])
		require.Len(t, listing.Records, 1)
		require.Equal(t, surveyTask.Record, listing.Records[0].ID)
		require.Equal(t, "laurie", listing.Records[0].Author)
		require.Equal(t, survey.String(), listing.Records[0].Item)
		page := rw.recordOf(t, surveyTask.Record)
		require.True(t, page.Record.Untrusted)
		_, err := domain.ParseResearchMarkdown(page.Body)
		require.NoError(t, err)
		tip := shell(t, repositoryOfTask(t, rw.store, survey).String(), "git", "rev-parse", domain.ReportRef(survey))
		commit, err := domain.ParseGitHash(tip)
		require.NoError(t, err)
		report, _, err := rw.b.Git.Show(t.Context(), repositoryOfTask(t, rw.store, survey).String(), commit, domain.ResearchReportFile)
		require.NoError(t, err)
		require.Equal(t, report, page.Body, "byte for byte")
		require.NotEmpty(t, page.History)
		require.Equal(t, "laurie", page.History[0].Author)
		require.Equal(t, "research: Survey rate-limiting algorithms", page.History[0].Subject)
		require.FileExists(t, filepath.Join(rw.cfg.VaultDir(), filepath.FromSlash(surveyTask.Record)+".md"))
	})

	t.Run("the code task started after the research was published", func(t *testing.T) {
		require.Greater(t, tl.startedSeq("limiter", 1), tl.publishedSeq("survey"))
		require.NotZero(t, tl.publishedSeq("survey"))
		require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "review": "pass"}, gateVerdicts(t, rw.taskWorld, limiter))
	})

	t.Run("the pull request carries the code and says the research is in Records and not on the branch", func(t *testing.T) {
		var shipped struct {
			Result struct {
				Goal struct {
					State string `json:"state"`
				} `json:"goal"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, mixed.ID)), &shipped))
		require.Equal(t, "shipped", shipped.Result.Goal.State)
		branch := mixed.Branch
		files := shell(t, rw.origin, "git", "ls-tree", "-r", "--name-only", "refs/heads/"+branch)
		require.Contains(t, files, "limiter.txt")
		require.NotContains(t, files, "report.md", "the research is not on the branch")
		body, err := os.ReadFile(filepath.Join(rw.ghDir, "pr-body.md"))
		require.NoError(t, err)
		require.Contains(t, string(body), "Task 1 of 2: `Survey rate-limiting algorithms` (research)")
		require.Contains(t, string(body), "Published to Records as `"+surveyTask.Record+"`. It is not part of this branch.")
		require.Contains(t, string(body), "Merged into "+branch+".")
	})

	researchOnly := rw.submitBrief(t, researchOnlyBrief)
	a.awaitGoal(researchOnly.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, researchOnly.ID))
	published := a.awaitGoal(researchOnly.ID, "shipped")
	onlyIDs := rw.goalTasks(t, researchOnly.ID)
	onlyTL := rw.timelineOf(t, researchOnly.ID, onlyIDs)

	t.Run("a goal whose work is all research ends published: no push card, no branch on the remote, no pull request", func(t *testing.T) {
		var page struct {
			Goal struct {
				State     string `json:"state"`
				Published bool   `json:"published"`
				Landings  []any  `json:"landings"`
			} `json:"goal"`
			Ship *struct {
				Diff *struct{} `json:"diff"`
			} `json:"ship"`
		}
		a.get("/api/v1/snapshot/goal/"+researchOnly.ID, &page)
		require.Equal(t, "shipped", page.Goal.State)
		require.True(t, page.Goal.Published)
		require.Empty(t, page.Goal.Landings)
		require.NotNil(t, page.Ship, "the page still lists what was delivered")
		require.Nil(t, page.Ship.Diff, "there is no branch to show a diff of")
		require.Equal(t, 2, published.Goal.Total)
		refs := shell(t, rw.origin, "git", "for-each-ref", "--format=%(refname)")
		require.Equal(t, "refs/heads/"+mixed.Branch, refs, "only the mixed goal was ever pushed")
		researchOnlyBranch, err := domain.ParseBranch(researchOnly.Branch)
		require.NoError(t, err)
		_, err = rw.b.Git.Head(t.Context(), repositoryOfGoal(t, rw.store, domain.GoalID(researchOnly.ID)), researchOnlyBranch)
		require.Error(t, err, "a goal of only research never makes a goal branch")
	})

	t.Run("both research tasks were published, one after the other by the same researcher, each in a session of its own", func(t *testing.T) {
		require.Equal(t, 3, rw.records(t).Counts["research"])
		first, second := onlyTL.started("libraries")[0], onlyTL.started("limits")[0]
		require.Greater(t, onlyTL.startedSeq("limits", 1), onlyTL.submissions("libraries")[0].seq, "Laurie is one persona: her second run starts after her first handed in")
		sessions := map[string]bool{rw.laurie.String(): true}
		for _, started := range []domain.TaskStarted{first, second} {
			r := rw.runOf(t, started.RunID.String())
			require.True(t, r.Detached)
			require.False(t, r.Resumes)
			require.False(t, sessions[r.Session], "a session nobody used before")
			sessions[r.Session] = true
		}
		require.Equal(t, rw.laurie, rw.conversationOf(t, "laurie"), "her conversation never changed")
		require.Equal(t, rw.gilfoyl, rw.conversationOf(t, "gilfoyle"))
	})

	t.Run("Laurie's and Gilfoyle's pages show task cards and the detached runs are out of the context meter", func(t *testing.T) {
		laurie := rw.threadOf(t, "laurie")
		cards := 0
		for _, kind := range kinds(laurie.Items) {
			if kind == "task" {
				cards++
			}
		}
		require.Equal(t, 3, cards, "the survey and the two questions")
		require.Equal(t, laurieBefore.Context, laurie.Context, "the meter still reads her conversation, not the research runs")
		require.Equal(t, rw.laurie.String(), laurie.Conversation)
		for _, item := range laurie.Items {
			require.False(t, item.Kind == "owner" && strings.HasPrefix(item.Text, "[scv-research]"), "the engine's prompt is not shown as her owner's message")
		}
		require.NotEmpty(t, gilfoyleBefore.Conversation)
		require.Equal(t, gilfoyleBefore.Conversation, rw.threadOf(t, "gilfoyle").Conversation)
	})

	t.Run("the standup lists the published goal under Shipped with a link to each record and no claim text", func(t *testing.T) {
		id := a.writeStandup()
		body := a.record(id).Body
		shipped := section(body, "Shipped")
		require.Contains(t, shipped, "Published to Records, nothing was pushed.")
		for _, tk := range rw.board(t).Tasks {
			if tk.Goal == researchOnly.ID {
				require.Contains(t, shipped, "[["+tk.Record+"|"+tk.Title+"]]")
			}
		}
		require.NotContains(t, body, "Library A implements", "a claim is never quoted")
		require.NotContains(t, body, "token bucket")
	})
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	found, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range found {
		names = append(names, e.Name())
	}
	return names
}

func (tl timeline) publishedSeq(key string) uint64 {
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskPublished); ok && tl.keys[ev.TaskID] == key {
			return s.seq
		}
	}
	return 0
}

func TestResearchWalk_ADetachedResearchRunLeftByAnEngineRestartIsResumedAsWhatItWasAndNeverBecomesLauriesConversation(t *testing.T) {
	t.Parallel()
	rw := newBareResearchWorld(t, nil, "SCV_FAKE_PACE=4s")
	require.Empty(t, rw.conversationOf(t, "laurie"), "she has never talked, so a run that wrongly became her conversation would show")
	mixed := rw.a.submit(rw.taskWorld)
	rw.a.awaitGoal(mixed.ID, "proposed")
	rw.a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, mixed.ID))
	var surveyRun string
	eventually.Until(t, func() bool {
		for _, tk := range rw.board(t).Tasks {
			if tk.Kind == "research" && tk.State == "active" && tk.Run != "" {
				surveyRun = tk.Run
			}
		}
		found, ok := rw.findRun(t, surveyRun)
		return ok && found.State == "live"
	}, time.Minute, 50*time.Millisecond, "the research run goes live")
	opened := rw.runOf(t, surveyRun)
	require.True(t, opened.Detached)

	rw.restart(t)

	eventually.Until(t, func() bool {
		detail, err := rw.b.Run.Detail(t.Context(), surveyRun, 0, 1000)
		require.NoError(t, err)
		resumed := 0
		for _, e := range detail.Events {
			if e.Event.EventName() == "run.resumed" {
				resumed++
			}
		}
		return resumed == 1 && detail.Run.State == "live" && !detail.Run.TurnRunning && detail.Run.Turns >= 1
	}, time.Minute, 100*time.Millisecond, "the scheduler resumes the research run and it answers the restart turn")
	resumedRun := rw.runOf(t, surveyRun)
	require.True(t, resumedRun.Detached, "it comes back as what it was")
	require.Equal(t, opened.Session, resumedRun.Session, "in the session it opened")
	require.Empty(t, rw.conversationOf(t, "laurie"), "and never becomes her conversation")
}

func TestResearchWalk_WithResearchMemoryOnTheResearchRunsResumeLauriesConversationLikeEveryOtherPersonasTasks(t *testing.T) {
	t.Parallel()
	rw := newBareResearchWorld(t, func(cfg *config.Config) { cfg.ResearchMemory = true })
	rw.laurie = talkTo(t, rw.taskWorld, "laurie")
	goal := rw.submitBrief(t, researchOnlyBrief)
	rw.a.awaitGoal(goal.ID, "proposed")
	rw.a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	rw.a.awaitGoal(goal.ID, "shipped")

	tl := rw.timelineOf(t, goal.ID, rw.goalTasks(t, goal.ID))

	for _, key := range []string{"libraries", "limits"} {
		r := rw.runOf(t, tl.started(key)[0].RunID.String())
		require.False(t, r.Detached, key)
		require.True(t, r.Resumes, key)
		require.Equal(t, rw.laurie.String(), r.Session, key, "it is her one conversation")
	}
	require.Equal(t, rw.laurie, rw.conversationOf(t, "laurie"))
	require.Equal(t, 2, rw.records(t).Counts["research"])
}

func TestResearchWalk_AReportTheReviewerSendsBackIsReplacedByASecondOneCommittedOnTheFirstAndOnlyTheSecondIsPublished(t *testing.T) {
	t.Parallel()
	rw := newBareResearchWorld(t, nil, "SCV_FAKE_RESEARCH_FLAW=1")
	goal := rw.submitBrief(t, researchOnlyBrief)
	rw.a.awaitGoal(goal.ID, "proposed")
	rw.a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	rw.a.awaitGoal(goal.ID, "shipped")
	ids := rw.goalTasks(t, goal.ID)
	tl := rw.timelineOf(t, goal.ID, ids)
	libraries := domain.TaskID(ids["libraries"])
	scratch := repositoryOfTask(t, rw.store, libraries).String()
	branch := domain.ReportRef(libraries)

	t.Run("the first report was sent back and the second run was a new attempt", func(t *testing.T) {
		require.Len(t, tl.started("libraries"), 2)
		receipts, err := rw.store.Receipts(t.Context(), libraries)
		require.NoError(t, err)
		var verdicts []string
		for _, r := range receipts {
			if r.Gate().String() == "review" {
				verdicts = append(verdicts, string(r.Review().Verdict()))
			}
		}
		require.Equal(t, []string{"changes_requested", "approved"}, verdicts)
	})

	t.Run("the second report is committed on the first and not on the engine's empty commit", func(t *testing.T) {
		log := shell(t, scratch, "git", "log", "--format=%s", "--reverse", branch)
		require.Equal(t, []string{"research: start", "research: Compare Go rate-limiting libraries", "research: Compare Go rate-limiting libraries"}, strings.Split(log, "\n"))
		tip := shell(t, scratch, "git", "rev-parse", branch)
		first := shell(t, scratch, "git", "rev-parse", tip+"^")
		require.Equal(t, "2", shell(t, scratch, "git", "rev-list", "--count", first), "the first report sits on the empty commit")
		require.Contains(t, shell(t, scratch, "git", "show", first+":"+domain.ResearchReportFile), "BUG:")
		require.NotContains(t, shell(t, scratch, "git", "show", tip+":"+domain.ResearchReportFile), "BUG:")
	})

	t.Run("the record is the second report byte for byte", func(t *testing.T) {
		var record string
		for _, tk := range rw.board(t).Tasks {
			if tk.ID == libraries.String() {
				record = tk.Record
			}
		}
		require.NotEmpty(t, record)
		page := rw.recordOf(t, record)
		require.NotContains(t, page.Body, "BUG:")
		tip, err := domain.ParseGitHash(shell(t, scratch, "git", "rev-parse", branch))
		require.NoError(t, err)
		report, _, err := rw.b.Git.Show(t.Context(), scratch, tip, domain.ResearchReportFile)
		require.NoError(t, err)
		require.Equal(t, report, page.Body)
	})
}
