package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestTaskAttempts_EachStartOpensAnAttemptOwnedByTheStarterAndLaterEventsBelongToTheLatestStarter(t *testing.T) {
	scope := domain.TaskScope{TaskID: "t1"}
	created := domain.TaskCreated{TaskScope: scope}
	first := domain.TaskStarted{TaskScope: scope, PersonaID: "dinesh", Attempt: 1}
	submitted := domain.TaskSubmitted{TaskScope: scope, Commit: "aaaaaaa"}
	refused := domain.TaskChangesRequested{TaskScope: scope, Gate: "build", Commit: "aaaaaaa"}
	second := domain.TaskStarted{TaskScope: scope, PersonaID: "bighead", Attempt: 2}
	resubmitted := domain.TaskSubmitted{TaskScope: scope, Commit: "bbbbbbb"}
	verified := domain.TaskVerified{TaskScope: scope, Commit: "bbbbbbb"}

	attempts := domain.TaskAttempts([]domain.Event{created, first, submitted, refused, second, resubmitted, verified})

	require.Equal(t, []domain.TaskAttempt{
		{Persona: "dinesh", Number: 1, Events: []domain.Event{first, submitted, refused}},
		{Persona: "bighead", Number: 2, Events: []domain.Event{second, resubmitted, verified}},
	}, attempts)
	require.Equal(t, []domain.AttemptCommit{{Commit: "aaaaaaa"}}, attempts[0].Commits())
	require.Equal(t, []domain.AttemptCommit{{Commit: "bbbbbbb"}}, attempts[1].Commits())
}

func TestTaskAttempts_ATaskThatWasNeverStartedHasNoAttempts(t *testing.T) {
	require.Empty(t, domain.TaskAttempts([]domain.Event{domain.TaskCreated{}, domain.TaskMadeReady{}}))
	require.Empty(t, domain.TaskAttempts(nil))
}

func TestTaskAttempt_CommitsListsEachCommitOnceInTheOrderItAppeared(t *testing.T) {
	attempt := domain.TaskAttempt{Events: []domain.Event{
		domain.TaskSubmitted{Commit: "aaaaaaa"},
		domain.TaskChangesRequested{Commit: "aaaaaaa"},
		domain.TaskSubmitted{Commit: "ccccccc"},
		domain.TaskVerified{Commit: "ccccccc"},
		domain.TaskMerged{Commit: "dddddddd"},
	}}

	require.Equal(t, []domain.AttemptCommit{{Commit: "aaaaaaa"}, {Commit: "ccccccc"}}, attempt.Commits())
}

func TestTaskAttempt_ADeliveryToSeveralRootsListsEachChangedRootsOwnCommitAndNotTheDigest(t *testing.T) {
	home, err := domain.ParseSubject("1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222")
	require.NoError(t, err)
	web, err := domain.ParseSubject("3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444")
	require.NoError(t, err)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "source", Subject: home}, {Root: "docs"}, {Root: "web", Subject: web}})
	require.NoError(t, err)
	digest := delivery.Subject().Commit().String()
	attempt := domain.TaskAttempt{Events: []domain.Event{
		domain.TaskSubmitted{Commit: digest, Delivery: delivery.Roots()},
		domain.TaskVerified{Commit: digest},
	}}

	require.Equal(t, []domain.AttemptCommit{{Root: "source", Commit: home.Commit().String()}, {Root: "web", Commit: web.Commit().String()}}, attempt.Commits())
	require.Equal(t, []domain.RootSubject{{Root: "source", Subject: home}, {Root: "web", Subject: web}}, attempt.RootsOf(digest))
	require.Nil(t, attempt.RootsOf("aaaaaaa"))
}
