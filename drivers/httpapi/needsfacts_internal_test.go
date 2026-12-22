package httpapi

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fixtureNotice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Href  string `json:"href"`
}

func (n fixtureNotice) notice() domain.Notice {
	return domain.Notice{Title: n.Title, Body: n.Body, Href: n.Href}
}

func TestNeedFacts_TheWireSnapshotsOfTheSharedFixtureGiveTheSameNeedsAndTheSameWordsTheInboxPagesShow(t *testing.T) {
	raw, err := os.ReadFile("../../domain/testdata/needs_wire.json")
	require.NoError(t, err)
	var file struct {
		Secret string `json:"secret"`
		Cases  []struct {
			Name    string                   `json:"name"`
			Desk    deskResponse             `json:"desk"`
			Board   boardResponse            `json:"board"`
			Goals   goalsResponse            `json:"goals"`
			Rooms   roomsResponse            `json:"rooms"`
			Roster  rosterSnapshotResponse   `json:"roster"`
			Asks    asksResponse             `json:"asks"`
			Confirm confirmationsDTO         `json:"confirmations"`
			Notes   proposalsSnapshotDTO     `json:"proposals"`
			Needs   []string                 `json:"needs"`
			Notices map[string]fixtureNotice `json:"notices"`
			Cards   map[string]string        `json:"cards"`
			Summary *fixtureNotice           `json:"summary"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Cases)
	require.NotEmpty(t, file.Secret)
	for _, c := range file.Cases {
		t.Run(c.Name, func(t *testing.T) {
			needs := domain.NeedsOf(needFactsOf(c.Desk, c.Board, c.Goals, c.Rooms, c.Roster, c.Asks, c.Confirm, c.Notes))
			var keys []string
			for _, need := range needs {
				keys = append(keys, need.Key)
				notice := domain.NoticeOf([]domain.Need{need})
				want := c.Notices[need.Key].notice()
				want.Card = c.Cards[need.Key]
				require.Equal(t, want, notice, need.Key)
				require.NotContains(t, notice.Title+notice.Body+notice.Href, "SECRET", need.Key)
			}
			require.ElementsMatch(t, c.Needs, keys)
			if c.Summary != nil {
				summary := domain.NoticeOf(needs)
				require.Equal(t, c.Summary.notice(), summary)
				require.False(t, strings.Contains(summary.Title+summary.Body, "SECRET"))
			}
		})
	}
}

func TestNeedFacts_TheBriefFactsOfTheSharedFixtureGiveABriefNeedAndTheWordsTheNotifierSays(t *testing.T) {
	raw, err := os.ReadFile("../../domain/testdata/needs_wire.json")
	require.NoError(t, err)
	var file struct {
		Briefs []struct {
			Name  string `json:"name"`
			Facts []struct {
				Key  string `json:"key"`
				Line string `json:"line"`
				Href string `json:"href"`
			} `json:"facts"`
			Needs   []string                 `json:"needs"`
			Notices map[string]fixtureNotice `json:"notices"`
		} `json:"briefs"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Briefs)
	for _, c := range file.Briefs {
		t.Run(c.Name, func(t *testing.T) {
			var facts domain.NeedFacts
			for _, fact := range c.Facts {
				facts.Brief = append(facts.Brief, domain.NeedDoneFact{Key: fact.Key, Line: fact.Line, Href: fact.Href})
			}
			needs := domain.NeedsOf(facts)
			var keys []string
			for _, need := range needs {
				keys = append(keys, need.Key)
				require.Equal(t, domain.NeedBrief, need.Kind)
				require.Equal(t, c.Notices[need.Key].notice(), domain.NoticeOf([]domain.Need{need}), need.Key)
			}
			require.ElementsMatch(t, c.Needs, keys)
		})
	}
}

func TestNeedFacts_ACardCarriesWhenItExpires(t *testing.T) {
	expires := time.Date(2026, 12, 22, 10, 0, 30, 123456789, time.UTC)
	desk := deskResponse{Runs: []runDTO{{PersonaID: "p1", Approvals: []approvalDTO{{ID: "a1", ExpiresAt: expires.Format(time.RFC3339Nano)}, {ID: "a2"}}}}}

	facts := needFactsOf(desk, boardResponse{}, goalsResponse{}, roomsResponse{}, rosterSnapshotResponse{}, asksResponse{}, confirmationsDTO{}, proposalsSnapshotDTO{})

	require.Len(t, facts.Approvals, 2)
	require.True(t, expires.Equal(facts.Approvals[0].ExpiresAt))
	require.True(t, facts.Approvals[1].ExpiresAt.IsZero())
}
