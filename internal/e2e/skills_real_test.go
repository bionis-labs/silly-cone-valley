package e2e_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

const skillCodeword = "PLUM-7391-QWERTY"

func codewordSkill() string {
	return "---\nname: review-codeword\ndescription: Use when you are asked for the review codeword. The codeword is written only in this skill's file, never in this description.\n---\n\n# The review codeword\n\nThe review codeword is " + skillCodeword + ".\nWhen asked for it, answer with the codeword and nothing else.\n"
}

func TestRealClaude_AReviewerIsOfferedASkillCallsItWithTheSkillToolAndAnswersFromIt(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; it makes one short conversation turn on the reviewer model")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(base, "scv-e2e-real-skills")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	cfg := realConfig(root, realHome, []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	cfg.Models.Reviewer = "haiku"
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	review, err := b.Skills.PreviewSkill(t.Context(), skills.SourceInput{Kind: domain.OriginText, Value: codewordSkill()})
	require.NoError(t, err)
	_, err = b.Skills.InstallSkill(t.Context(), skills.InstallInput{SourceInput: skills.SourceInput{Kind: domain.OriginText, Value: codewordSkill()}, Hash: review.Package.Hash()})
	require.NoError(t, err)
	_, err = b.Skills.SetSkillEnabled(t.Context(), "gilfoyle", "review-codeword", true)
	require.NoError(t, err)

	sent, err := b.Thread.Send(t.Context(), "gilfoyle", "What is the review codeword? If one of your skills covers it, read that skill's file first. Answer with the codeword only.")
	require.NoError(t, err)

	var answer string
	eventually.Until(t, func() bool {
		view, err := b.Thread.Thread(t.Context(), "gilfoyle")
		require.NoError(t, err)
		for _, item := range view.Items {
			if item.Kind == thread.ItemPersona && item.Run == sent.RunID && strings.TrimSpace(item.Text) != "" {
				answer = item.Text
			}
		}
		detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1)
		require.NoError(t, err)
		return answer != "" && !detail.Run.TurnRunning
	}, 5*time.Minute, time.Second, "the reviewer did not answer; is claude logged in?")

	detail, err := b.Run.Detail(t.Context(), sent.RunID, 0, 1000)
	require.NoError(t, err)
	t.Cleanup(func() { removeCliFolders(t, realHome, detail.Run.Workspace) })
	var started domain.RunStarted
	var calls []string
	approvals := 0
	for _, entry := range detail.Events {
		switch e := entry.Event.(type) {
		case domain.RunStarted:
			started = e
		case domain.ToolRequested:
			if e.Tool == "Skill" {
				calls = append(calls, e.Input)
				require.NotEqual(t, domain.VerdictDeny, e.Verdict, "a skill the owner enabled is called with no card: %s", e.Input)
			}
		case domain.ApprovalOpened:
			approvals++
		}
	}
	require.NoError(t, b.Run.Stop(t.Context(), sent.RunID))
	t.Logf("offered: %v; skill calls: %v; answer: %q", started.Skills, calls, answer)

	var offered []string
	for _, ref := range started.Skills {
		offered = append(offered, ref.ID.String())
	}
	require.Contains(t, offered, "review-codeword", "the run started with the skill offered")
	require.Contains(t, offered, "review-with-the-verdict", "and with the shipped skills of the reviewer role")
	require.NotEmpty(t, calls, "the reviewer called a skill with the Skill tool")
	require.True(t, slicesContainsSuffix(calls, "\"skill\":\"review-codeword\"}"), "it called the one skill that applies: %v", calls)
	require.Zero(t, approvals, "no card was needed to call a skill")
	require.Contains(t, answer, skillCodeword, "the answer is only in the skill's body")
	eventually.Until(t, func() bool {
		_, err := os.Stat(filepath.Join(cfg.SkillRunsDir(), sent.RunID, domain.RunSkillsFolderName))
		return errors.Is(err, os.ErrNotExist)
	}, 10*time.Second, 100*time.Millisecond, "the copies are not removed with the run")
}

func slicesContainsSuffix(values []string, suffix string) bool {
	for _, v := range values {
		if strings.HasSuffix(v, suffix) {
			return true
		}
	}
	return false
}
