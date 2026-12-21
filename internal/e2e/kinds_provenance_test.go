package e2e_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const (
	researchSubmitTool   = domain.GatewayToolPrefix + "research_submit"
	webFetchTool         = domain.WebFetchTool
	recordsReadTool      = domain.GatewayToolPrefix + "records_read"
	workSubmitTool       = domain.GatewayToolPrefix + "work_submit"
	memoryNoticeOpening  = " wrote this from memory, and no source was opened."
	publishedNotBranched = "Published to Records as `%s`. It is not part of this branch."
)

type kindsStore interface {
	After(ctx context.Context, seq uint64, limit int) ([]feed.Entry, error)
	Receipts(ctx context.Context, id domain.TaskID) ([]domain.Receipt, error)
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
}

type kindsProof struct {
	b                *bridges.Bridges
	store            kindsStore
	goalID           string
	invocations      [][]string
	prBody           string
	branchFiles      []string
	strictInputReads bool
}

func runEntries(t *testing.T, b *bridges.Bridges, runID string) []feed.Entry {
	t.Helper()
	var all []feed.Entry
	var after uint64
	for {
		detail, err := b.Run.Detail(t.Context(), runID, after, 500)
		require.NoError(t, err)
		all = append(all, detail.Events...)
		if !detail.More || len(detail.Events) == 0 {
			return all
		}
		after = detail.Events[len(detail.Events)-1].Seq
	}
}

func eventsOf(entries []feed.Entry) []domain.Event {
	events := make([]domain.Event, len(entries))
	for i, e := range entries {
		events[i] = e.Event
	}
	return events
}

func invocationFor(invocations [][]string, session string) []string {
	for _, args := range invocations {
		if at := slices.Index(args, "--session-id"); at >= 0 && at+1 < len(args) && args[at+1] == session {
			return args
		}
	}
	return nil
}

func valueAfter(args []string, flag string) (string, bool) {
	at := slices.Index(args, flag)
	if at < 0 || at+1 >= len(args) {
		return "", false
	}
	return args[at+1], true
}

func (k kindsProof) tasks(t *testing.T) (research, document, code domain.Task) {
	t.Helper()
	view, err := k.b.Goal.Get(t.Context(), k.goalID)
	require.NoError(t, err)
	require.Len(t, view.Plan.Items, 3, "the plan holds exactly one task of each kind")
	byKey := map[string]string{}
	for _, p := range view.Tasks {
		byKey[p.Key] = p.Task
	}
	keyOf := map[domain.TaskKind]string{}
	for _, item := range view.Plan.Items {
		kind, err := domain.ParseTaskKind(item.Kind)
		require.NoError(t, err)
		require.NotContains(t, keyOf, kind, "one task of kind %s", kind)
		keyOf[kind] = item.Key
	}
	for kind, key := range keyOf {
		require.NotEmpty(t, byKey[key], "the %s task exists", kind)
	}
	get := func(kind domain.TaskKind) domain.Task {
		id, err := domain.ParseTaskID(byKey[keyOf[kind]])
		require.NoError(t, err)
		task, err := k.store.GetTask(t.Context(), id)
		require.NoError(t, err)
		return task
	}
	return get(domain.KindResearch), get(domain.KindDocument), get(domain.KindCode)
}

func (k kindsProof) startedRuns(t *testing.T, task domain.Task) []domain.TaskStarted {
	t.Helper()
	entries, err := k.store.After(t.Context(), 0, 10_000_000)
	require.NoError(t, err)
	var started []domain.TaskStarted
	for _, e := range entries {
		if ev, ok := e.Event.(domain.TaskStarted); ok && ev.TaskID == task.ID() {
			started = append(started, ev)
		}
	}
	require.NotEmpty(t, started, "task %s was started", task.ID())
	return started
}

func (k kindsProof) seqOf(t *testing.T, match func(domain.Event) bool) uint64 {
	t.Helper()
	entries, err := k.store.After(t.Context(), 0, 10_000_000)
	require.NoError(t, err)
	for _, e := range entries {
		if match(e.Event) {
			return e.Seq
		}
	}
	return 0
}

func (k kindsProof) runView(t *testing.T, id string) (view struct {
	Session  string
	Resumes  bool
	Detached bool
	Confined bool
}) {
	t.Helper()
	desk, err := everyRun(t, k.b.Run)
	require.NoError(t, err)
	for _, r := range desk.Runs {
		if r.ID == id {
			view.Session, view.Resumes, view.Detached, view.Confined = r.Session, r.Resumes, r.Detached, r.Confined
			return view
		}
	}
	require.FailNow(t, "no such run", id)
	return view
}

func countRequests(entries []feed.Entry, tool string) int {
	total := 0
	for _, e := range entries {
		if ev, ok := e.Event.(domain.ToolRequested); ok && ev.Tool == tool {
			total++
		}
	}
	return total
}

func (k kindsProof) verdicts(t *testing.T, task domain.Task) map[string]string {
	t.Helper()
	receipts, err := k.store.Receipts(t.Context(), task.ID())
	require.NoError(t, err)
	out := map[string]string{}
	for _, r := range receipts {
		out[r.Gate().String()] = string(r.Verdict())
	}
	return out
}

func announcedTools(entries []feed.Entry) []string {
	for _, e := range entries {
		if ev, ok := e.Event.(domain.RunInitValidated); ok {
			return ev.Tools
		}
	}
	return nil
}

func requireNoCard(t *testing.T, entries []feed.Entry) {
	t.Helper()
	for _, e := range entries {
		if ev, ok := e.Event.(domain.ApprovalOpened); ok {
			require.FailNow(t, "the run opened a card", "%s %s", ev.Tool, ev.Input)
		}
	}
}

func requireNoCardAndNoEngineWeb(t *testing.T, entries []feed.Entry) {
	t.Helper()
	requireNoCard(t, entries)
	require.NotContains(t, gatewayTools(announcedTools(entries)), webFetchTool, "only a research run and its review get the engine's web_fetch")
}

func (k kindsProof) check(t *testing.T) {
	t.Helper()
	research, document, code := k.tasks(t)
	researchRuns := k.startedRuns(t, research)
	documentRuns := k.startedRuns(t, document)

	t.Run("the plan puts the research first, the document after it and the code after the document", func(t *testing.T) {
		view, err := k.b.Goal.Get(t.Context(), k.goalID)
		require.NoError(t, err)
		keys := map[domain.TaskKind]string{}
		deps := map[string][]string{}
		for _, item := range view.Plan.Items {
			kind, _ := domain.ParseTaskKind(item.Kind)
			keys[kind] = item.Key
			deps[item.Key] = item.DependsOnKeys
		}
		for _, task := range []domain.Task{research, document, code} {
			require.Contains(t, task.Kind().Roles(), task.Role(), "the %s task has a role of its kind", task.Kind())
		}
		require.Empty(t, deps[keys[domain.KindResearch]])
		require.Contains(t, deps[keys[domain.KindDocument]], keys[domain.KindResearch], "the document waits for the research, so its record is the document's input")
		require.Contains(t, deps[keys[domain.KindCode]], keys[domain.KindDocument], "the code waits for the document")
	})

	t.Run("Laurie's run was a regular session, detached, in a session of its own, with the research tools of the gateway and no card", func(t *testing.T) {
		for _, started := range researchRuns {
			id := started.RunID.String()
			view := k.runView(t, id)
			entries := runEntries(t, k.b, id)
			require.True(t, view.Detached)
			require.False(t, view.Resumes)
			require.False(t, view.Confined, "a research run is the regular session")
			requireNoCard(t, entries)
			require.ElementsMatch(t, []string{researchSubmitTool, webFetchTool, domain.GatewayToolPrefix + "owner_ask", domain.GatewayToolPrefix + "owner_ask_withdraw", domain.GatewayToolPrefix + "owner_share", domain.GatewayToolPrefix + "task_progress", domain.GatewayToolPrefix + "work_block", domain.GatewayToolPrefix + "work_note", domain.GatewayToolPrefix + domain.KnowledgeSaveTool, domain.GatewayToolPrefix + domain.KnowledgeRetireTool, domain.GatewayToolPrefix + domain.ColleagueAskTool, domain.GatewayToolPrefix + domain.ColleagueAnswerTool}, gatewayTools(announcedTools(entries)))
			if len(k.invocations) > 0 {
				args := invocationFor(k.invocations, view.Session)
				require.NotNil(t, args, "the CLI process of the run %s was recorded", id)
				require.NotContains(t, args, "--tools", "the regular session keeps the owner's tools")
				require.NotContains(t, args, "--resume")
				require.NotContains(t, args, "--agents")
			}
		}
	})

	t.Run("a run of the research task submitted a report and the research gates passed", func(t *testing.T) {
		accepted := -1
		for i, started := range researchRuns {
			submitted := k.seqOf(t, func(e domain.Event) bool {
				ev, ok := e.(domain.TaskSubmitted)
				return ok && ev.TaskID == research.ID() && ev.RunID == started.RunID
			})
			calls := countRequests(runEntries(t, k.b, started.RunID.String()), researchSubmitTool)
			t.Logf("research run %d called research_submit %d times, so the engine refused %d reports; the engine accepted one from it: %t", i+1, calls, max(calls-1, 0), submitted != 0)
			if submitted != 0 && accepted < 0 {
				accepted = i
			}
		}
		require.GreaterOrEqual(t, accepted, 0, "the engine accepted a report from a run of the research task")
		t.Logf("the first accepted report came from research run %d of %d", accepted+1, len(researchRuns))
		verdicts := k.verdicts(t, research)
		for _, gate := range []string{"guard", "checklist", "artifact", "review"} {
			require.Equal(t, "pass", verdicts[gate], gate)
		}
	})

	t.Run("the record is research, untrusted, by Laurie, for the task, and every opened flag is the engine's own fact", func(t *testing.T) {
		k.b.Records.Start()
		<-k.b.Records.Ready()
		detail, err := k.b.Records.Get(t.Context(), research.Record().String())
		require.NoError(t, err)
		require.Equal(t, "research", detail.Record.Type)
		require.Equal(t, "laurie", detail.Record.Author)
		require.Equal(t, research.ID().String(), detail.Record.Item)
		require.True(t, detail.Record.Untrusted)
		doc, err := domain.ParseResearchMarkdown(detail.Body)
		require.NoError(t, err, "the body is the engine's own report format")
		evidence, err := k.b.Work.Evidence(t.Context(), research)
		require.NoError(t, err)
		opened := 0
		for _, source := range doc.Report().Sources() {
			require.Equal(t, evidence.Opens(source), source.Opened(), "source %s is marked opened exactly when the engine fetched it with a 2xx", source.ID())
			if source.Opened() {
				opened++
			}
		}
		if first, _, _ := strings.Cut(detail.Body, "\n"); opened == 0 {
			require.Contains(t, first, memoryNoticeOpening, "nothing was opened, so the notice says so")
		}
		t.Logf("the report has %d opened sources of %d", opened, len(doc.Report().Sources()))
		t.Logf("the report has %d claims and %d sources", len(doc.Report().Claims()), len(doc.Report().Sources()))
	})

	t.Run("Gilfoyle reviewed the report in a fresh detached regular session with the review tools and the engine's web_fetch", func(t *testing.T) {
		desk, err := everyRun(t, k.b.Run)
		require.NoError(t, err)
		researchVerified := k.seqOf(t, func(e domain.Event) bool {
			verified, ok := e.(domain.TaskVerified)
			return ok && verified.TaskID == research.ID()
		})
		seen := 0
		for _, r := range desk.Runs {
			if r.PersonaID != "gilfoyle" || !r.Detached {
				continue
			}
			entries := runEntries(t, k.b, r.ID)
			if entries[0].Seq > researchVerified {
				continue
			}
			seen++
			require.False(t, r.Resumes)
			reviewer, err := k.store.Get(t.Context(), "gilfoyle")
			require.NoError(t, err)
			require.NotEmpty(t, reviewer.Conversation(), "the reviewer has a conversation from the document and code reviews")
			require.NotEqual(t, reviewer.Conversation().String(), r.Session, "not the reviewer's conversation")
			requireNoCard(t, entries)
			require.False(t, r.Confined, "a reviewer is the regular session")
			require.Contains(t, gatewayTools(announcedTools(entries)), webFetchTool, "the research review opens sources through the engine")
			require.NotContains(t, gatewayTools(announcedTools(entries)), researchSubmitTool)
			if len(k.invocations) > 0 {
				args := invocationFor(k.invocations, r.Session)
				require.NotNil(t, args)
				require.NotContains(t, args, "--tools")
				require.NotContains(t, args, "--agents", "no subagent to hand a pass to")
			}
		}
		require.Positive(t, seen, "the research review was a detached run")
	})

	t.Run("the document task has the research as its input, in a detached run with no card and no web, and every read it made was of that record", func(t *testing.T) {
		require.Contains(t, document.Deps(), research.ID())
		k.b.Records.Start()
		<-k.b.Records.Ready()
		record, err := k.b.Records.Get(t.Context(), research.Record().String())
		require.NoError(t, err)
		var all []domain.Event
		requested := 0
		for _, started := range documentRuns {
			id := started.RunID.String()
			view := k.runView(t, id)
			require.True(t, view.Detached, "a task with inputs runs detached")
			require.False(t, view.Resumes)
			entries := runEntries(t, k.b, id)
			requireNoCardAndNoEngineWeb(t, entries)
			require.Contains(t, announcedTools(entries), recordsReadTool)
			for _, e := range entries {
				if ev, ok := e.Event.(domain.ToolRequested); ok && ev.Tool == recordsReadTool {
					requested++
					require.NotEqual(t, domain.VerdictDeny, ev.Verdict, "no records_read was refused")
				}
			}
			all = append(all, eventsOf(entries)...)
		}
		reads := domain.RecordReads(all)
		for _, read := range reads {
			require.Equal(t, research.Record(), read.Record, "every read named the input record")
		}
		full := domain.ReadInFull(utf8.RuneCountInString(record.Body), reads, research.Record())
		firstRead, firstSubmit := -1, -1
		for i, e := range all {
			if ev, ok := e.(domain.ToolRequested); ok {
				switch ev.Tool {
				case recordsReadTool:
					if firstRead < 0 {
						firstRead = i
					}
				case workSubmitTool:
					if firstSubmit < 0 {
						firstSubmit = i
					}
				}
			}
		}
		readFirst := firstRead >= 0 && firstSubmit > firstRead
		t.Logf("the document task asked for %d records_read calls, %d of them read a page; it read the whole record: %t; it read before it submitted: %t", requested, len(reads), full, readFirst)
		if k.strictInputReads {
			require.NotEmpty(t, reads)
			require.True(t, full, "he read the record to its last character")
			require.True(t, readFirst, "the first read came before the first submit")
		}
	})

	t.Run("every task passed its gates, the document with the artifact check", func(t *testing.T) {
		for _, c := range []struct {
			task  domain.Task
			gates []string
		}{
			{document, []string{"guard", "checklist", "artifact", "review"}},
			{code, []string{"guard", "checklist", "review"}},
		} {
			verdicts := k.verdicts(t, c.task)
			for _, gate := range c.gates {
				require.Equal(t, "pass", verdicts[gate], "%s %s", c.task.Kind(), gate)
			}
		}
	})

	t.Run("the order of events: the research was published, then the document started, merged, and only then the code started", func(t *testing.T) {
		published := k.seqOf(t, func(e domain.Event) bool { ev, ok := e.(domain.TaskPublished); return ok && ev.TaskID == research.ID() })
		documentStarted := documentRuns[0]
		started := k.seqOf(t, func(e domain.Event) bool {
			ev, ok := e.(domain.TaskStarted)
			return ok && ev.TaskID == documentStarted.TaskID && ev.RunID == documentStarted.RunID
		})
		merged := k.seqOf(t, func(e domain.Event) bool { ev, ok := e.(domain.TaskMerged); return ok && ev.TaskID == document.ID() })
		codeStarted := k.seqOf(t, func(e domain.Event) bool { ev, ok := e.(domain.TaskStarted); return ok && ev.TaskID == code.ID() })
		require.NotZero(t, published)
		require.Greater(t, started, published)
		require.Greater(t, merged, started)
		require.Greater(t, codeStarted, merged, "Dinesh's task started only after Richard's merged")
	})

	t.Run("the goal's pull request says the research was published to Records and is not on the branch", func(t *testing.T) {
		require.Contains(t, k.prBody, fmt.Sprintf(publishedNotBranched, research.Record()))
		require.Contains(t, k.prBody, "(research)")
		_, rest, _ := strings.Cut(k.prBody, "(research)\n")
		section, _, _ := strings.Cut(rest, "\nTask ")
		require.NotEmpty(t, section)
		require.NotContains(t, section, "Checks on the merged tree", "a research task is published and has no merged tree")
		require.NotEmpty(t, k.branchFiles)
		require.NotContains(t, k.branchFiles, domain.ResearchReportFile)
	})
}
