package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestResearchProfile_ChecksTheGuardTheChecklistTheReportAndTheReview(t *testing.T) {
	gates := domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{}).Gates()

	var ids []string
	for _, g := range gates {
		ids = append(ids, g.ID().String())
	}

	require.Equal(t, []string{"guard", "checklist", "artifact", "review"}, ids)
	require.Equal(t, domain.GateArtifact, gates[2].Kind())
	require.Equal(t, domain.ArtifactResearch, gates[2].Target())
	require.Equal(t, []string{"sources", "labels", "question", "scope"}, gates[3].Categories())
}

func TestCheckDiff_AResearchTaskMayChangeOnlyTheReportWhateverItsScope(t *testing.T) {
	guard := guardOf(domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{}))
	scope, err := domain.ParsePathPattern("docs/**")
	require.NoError(t, err)

	for name, tt := range map[string]struct {
		changes []domain.FileChange
		want    []domain.GuardRule
	}{
		"the report added":          {[]domain.FileChange{{Path: "report.md", Kind: domain.ChangeAdded}}, nil},
		"the report changed":        {[]domain.FileChange{{Path: "report.md", Kind: domain.ChangeModified, LinesBefore: 40, LinesGone: 40}}, nil},
		"another file":              {[]domain.FileChange{{Path: "notes.md", Kind: domain.ChangeAdded}}, []domain.GuardRule{domain.GuardNotReport}},
		"a code file":               {[]domain.FileChange{{Path: "main.go", Kind: domain.ChangeAdded}}, []domain.GuardRule{domain.GuardNotReport}},
		"the report in a folder":    {[]domain.FileChange{{Path: "docs/report.md", Kind: domain.ChangeAdded}}, []domain.GuardRule{domain.GuardNotReport}},
		"another case":              {[]domain.FileChange{{Path: "REPORT.md", Kind: domain.ChangeAdded}}, []domain.GuardRule{domain.GuardNotReport}},
		"a configuration file":      {[]domain.FileChange{{Path: "project.json", Kind: domain.ChangeModified}}, []domain.GuardRule{domain.GuardNotReport}},
		"the report and a stranger": {[]domain.FileChange{{Path: "report.md", Kind: domain.ChangeAdded}, {Path: "x.txt", Kind: domain.ChangeAdded}}, []domain.GuardRule{domain.GuardNotReport}},
	} {
		t.Run(name, func(t *testing.T) {
			var rules []domain.GuardRule
			for _, v := range domain.CheckDiff(guard, []domain.PathPattern{scope}, "", tt.changes) {
				rules = append(rules, v.Rule)
			}

			require.Equal(t, tt.want, rules)
		})
	}
}
