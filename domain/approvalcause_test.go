package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestPolicy_EveryAskNamesItsCause(t *testing.T) {
	asks := map[domain.ApprovalCause]domain.PolicyDecision{
		domain.CauseRuntimeAsk: domain.RegularAsk(domain.ToolBash),
	}
	for cause, d := range asks {
		require.Equal(t, domain.VerdictAsk, d.Verdict, cause)
		require.Equal(t, domain.TierT2, d.Tier, cause)
		require.Equal(t, cause, d.Cause)
	}
	for _, cause := range domain.ApprovalCauses() {
		require.Contains(t, asks, cause, "no policy path in this test gives the cause %s", cause)
	}
}

func TestPolicy_OnlyAnAskCarriesACause(t *testing.T) {
	for _, d := range []domain.PolicyDecision{domain.Decide("mcp__scv__room_say"), domain.Decide(domain.ToolBash), domain.LeftToRuntime()} {
		require.NotEqual(t, domain.VerdictAsk, d.Verdict)
		require.Empty(t, d.Cause)
	}
}

func TestPolicySource_EveryAskInTheDomainSetsACause(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	asks := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		ast.Inspect(parsed, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isNamed(lit.Type, "PolicyDecision") {
				return true
			}
			fields := map[string]ast.Expr{}
			for _, el := range lit.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					fields[kv.Key.(*ast.Ident).Name] = kv.Value
				}
			}
			if verdict, ok := fields["Verdict"].(*ast.Ident); ok && verdict.Name == "VerdictAsk" {
				asks++
				require.Contains(t, fields, "Cause", "%s: a PolicyDecision that asks the owner must say why with a Cause", file)
			}
			return true
		})
	}
	require.Equal(t, 1, asks, "the policy has a different number of ways to ask the owner than this test knows: map the new one to an ApprovalCause and update TestPolicy_EveryAskNamesItsCause")
}

func isNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

func TestParseApprovalCause_KnowsEveryCauseAndRefusesAnEmptyOrUnknownOne(t *testing.T) {
	for _, cause := range domain.ApprovalCauses() {
		got, err := domain.ParseApprovalCause(cause.String())
		require.NoError(t, err)
		require.Equal(t, cause, got)
	}
	for _, refused := range []string{"", "harmless"} {
		_, err := domain.ParseApprovalCause(refused)
		require.Error(t, err, refused)
	}
}

func TestOpenApproval_KeepsTheCauseAndRefusesARequestWithoutOne(t *testing.T) {
	r := runIn(t, domain.RunStateLive)
	r, events, err := r.OpenApproval(request("a"), at)
	require.NoError(t, err)
	require.Equal(t, domain.CauseRuntimeAsk, events[0].(domain.ApprovalOpened).Cause)
	without := request("b")
	without.Cause = ""
	_, _, err = r.OpenApproval(without, at)
	require.ErrorIs(t, err, domain.ErrInvalid)

	require.Equal(t, domain.CauseRuntimeAsk, r.OpenApprovals()[0].Cause())
	restored, err := domain.RestoreRun(r.Snapshot())
	require.NoError(t, err)
	require.Equal(t, r, restored)
	snapshot := r.Snapshot()
	snapshot.Approvals[0].Cause = "harmless"
	_, err = domain.RestoreRun(snapshot)
	require.Error(t, err)
}
