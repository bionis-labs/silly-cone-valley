package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	fileInObjective = regexp.MustCompile(`Commit (\S+) to the repository`)
	criterionLine   = regexp.MustCompile(`(?m)^(a\d+)\. `)
	goalTipHash     = regexp.MustCompile("git merge ([0-9a-f]{40})")
)

const (
	sentBackByMerge  = "could not take it into the goal's branch"
	sentBackByReview = "the reviewer asked for changes"
	sentBackByCons   = "consult asked for changes"
	seededBugFile    = "beta.txt"
	sharedFile       = "shared.txt"
	paceEnv          = "SCV_FAKE_PACE"
	barrierEnv       = "SCV_FAKE_BARRIER"
	paceOnlyEnv      = "SCV_FAKE_PACE_ONLY"
	barrierWait      = 2 * time.Minute
)

const documentBody = "# The limiter contract\n\nThe limiter answers 429 over the limit. See the [readme](../README.md) and the [scope](#scope).\n\n## Scope\n\nOne limiter.\n"

func (f *fake) documentsTurn(text string) {
	if strings.Contains(text, hostMarker) {
		f.init()
		f.proposeOnce(documentsPlan)
		f.result("planned", false, "completed")
		return
	}
	f.floorTurn(text)
}

func (f *fake) rolesTurn(text string) {
	if strings.Contains(text, hostMarker) {
		f.init()
		f.proposeOnce(rolesPlan)
		f.result("planned", false, "completed")
		return
	}
	f.floorTurn(text)
}

func (f *fake) floorTurn(text string) {
	switch {
	case strings.Contains(text, hostMarker):
		f.hostAnswerOrPlanTurn(text)
	case strings.Contains(text, reviewMarker) && f.scenario == "floorsilent":
		f.reviewSilentTurn()
	case strings.Contains(text, reviewMarker):
		f.floorReviewTurn(text)
	default:
		f.floorBuildTurn(text)
	}
}

func paced(prompt string) bool {
	only := os.Getenv(paceOnlyEnv)
	return only == "" || strings.Contains(prompt, only)
}

func (f *fake) pace() {
	d, err := time.ParseDuration(os.Getenv(paceEnv))
	if err != nil {
		return
	}
	select {
	case <-time.After(d):
	case <-f.eof:
		os.Exit(0)
	}
}

func (f *fake) barrier(file string) {
	dir, count, ok := strings.Cut(os.Getenv(barrierEnv), ",")
	want, err := strconv.Atoi(count)
	if !ok || err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, file), nil, 0o644)
	for deadline := time.Now().Add(barrierWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) >= want {
			return
		}
	}
}

func gitIn(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-c", "user.name=Fake builder", "-c", "user.email=fake@example.com", "-c", "commit.gpgsign=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)...)
	cmd.Dir = dir
	return cmd.Run()
}

func (f *fake) floorBuildTurn(text string) {
	f.recordArgs()
	f.init()
	if argAfter("--mcp-config") == "" || !strings.HasPrefix(text, "[scv-work]") {
		f.text("This stand-in only builds goal tasks. Start a goal to watch it work.")
		f.result("chat", false, "completed")
		return
	}
	if paced(text) {
		f.pace()
	}
	inputs := f.readInputs(text)
	dir, err := os.Getwd()
	if err != nil {
		f.text("cannot find the working folder: " + err.Error())
		f.result("failed", true, "completed")
		return
	}
	file := "work.txt"
	if m := fileInObjective.FindStringSubmatch(text); m != nil {
		file = m[1]
	}
	if strings.Contains(text, roomBlock) && file == "gamma.txt" && !strings.Contains(text, codeDecisionSeen) {
		f.barrier(file)
		f.blockOnSibling(text)
		return
	}
	switch {
	case strings.Contains(text, sentBackByMerge):
		kept := "both sides kept\n"
		if strings.Contains(text, roomConflict) && !strings.Contains(text, codeDecisionSeen) {
			kept = file + " insists\n"
		}
		mergeTheGoal(dir, text, kept)
	case strings.Contains(text, codeDecisionSeen) && strings.Contains(text, "the first one, the newest, holds"):
		_ = os.WriteFile(filepath.Join(dir, file), []byte("decided twice\n"), 0o644)
	case strings.Contains(text, codeDecisionSeen):
		_ = os.WriteFile(filepath.Join(dir, file), []byte("decided\n"), 0o644)
	case strings.Contains(text, sentBackByReview), strings.Contains(text, sentBackByCons):
		_ = os.WriteFile(filepath.Join(dir, file), []byte("fixed\n"), 0o644)
	default:
		if file == "alpha.txt" || file == seededBugFile || file == "gamma.txt" {
			f.barrier(file)
		}
		body := "ok\n"
		if file == seededBugFile {
			body = "BUG: compares with < where <= was meant\n"
		}
		if strings.HasSuffix(file, ".md") {
			body = documentBody
			if m := claimText.FindStringSubmatch(inputs); m != nil {
				body += "\n> " + m[1] + "\n"
			}
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, file)), 0o755)
		_ = os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644)
		if file == "alpha.txt" || file == "gamma.txt" || strings.Contains(text, roomConflict) {
			_ = os.WriteFile(filepath.Join(dir, sharedFile), []byte(strings.TrimSuffix(file, ".txt")+"\n"), 0o644)
		}
	}
	if shared := os.Getenv("SCV_SHARED"); shared != "" {
		_ = os.WriteFile(filepath.Join(shared, "built-"+filepath.Base(file)), []byte(dir+"\n"), 0o644)
	}
	if err := gitIn(dir, "add", "-A"); err == nil {
		_ = gitIn(dir, "commit", "--quiet", "-m", "work on "+file)
	}
	accepted := handingIn(file)
	if reply := f.submitFloorWork(text, file); strings.Contains(reply.text, sentBackByMerge) {
		mergeTheGoal(dir, reply.text, "both sides kept\n")
		_ = gitIn(dir, "add", "-A")
		_ = gitIn(dir, "commit", "--quiet", "-m", "take in the goal")
		f.submitFloorWork(text, file)
	}
	accepted()
	f.result("built", false, "completed")
}

func mergeTheGoal(dir, report, kept string) {
	if m := goalTipHash.FindStringSubmatch(report); m != nil {
		_ = gitIn(dir, "merge", "--no-edit", m[1])
	}
	_ = os.WriteFile(filepath.Join(dir, sharedFile), []byte(kept), 0o644)
}

func (f *fake) submitFloorWork(text, file string) toolReply {
	var entries []string
	for _, m := range criterionLine.FindAllStringSubmatch(text, -1) {
		entries = append(entries, fmt.Sprintf(`{"criterion":%q,"met":true,"evidence":%q}`, m[1], file))
	}
	review := ""
	if file == raisedFile {
		review = builderRaise
	}
	reply, err := f.hookedCall("work_submit", `{"checklist":[`+strings.Join(entries, ",")+`]`+review+`}`)
	switch {
	case err != nil:
		f.text("work_submit failed: " + err.Error())
	case reply.isError:
		f.text("work_submit rejected: " + reply.text)
	default:
		f.text("work_submit accepted: " + reply.text)
	}
	return reply
}

func (f *fake) floorReviewTurn(text string) {
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	awaitHandIns(text)
	f.pace()
	diff, err := gatewayReply("review_diff", "{}")
	if err == nil && strings.Contains(diff.text, "BUG:") {
		findings := fmt.Sprintf(`[{"severity":"major","category":%q,"path":%q,"line":1,"text":"the comparison is off by one","fix":"use <= where < was written"}]`, facts.categories[0], facts.path)
		f.giveVerdict(fmt.Sprintf(`{"verdict":"changes_requested","reasoning":"I read the diff and checked every category.","categories":[{"category":%q,"result":"fail","evidence":%s}],"findings":%s}`, facts.categories[0], facts.evidence(), findings))
	} else {
		f.approve(facts)
	}
	f.result("reviewed", false, "completed")
}
