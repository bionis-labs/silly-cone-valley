//go:build !android

package mobile

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const (
	macID     = domain.HostID("alex@home.example:22")
	otherID   = domain.HostID("alex@other.example:22")
	freshPage = "http://127.0.0.1:41000/mobile.html#t=NEW"
	startPage = "https://wails.localhost/"
)

type scriptedConnector struct {
	mu      sync.Mutex
	answers []connectAnswer
	calls   int
}

type connectAnswer struct {
	page   string
	err    error
	during func()
}

func (c *scriptedConnector) Connect(context.Context, domain.HostID) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	answer := c.answers[min(c.calls, len(c.answers)-1)]
	c.calls++
	if answer.during != nil {
		answer.during()
	}
	return answer.page, answer.err
}

func (c *scriptedConnector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

type navLog struct {
	mu     sync.Mutex
	pages  []string
	states []string
}

func (n *navLog) Reconnecting(name string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.states = append(n.states, "reconnecting:"+name)
	return nil
}

func (n *navLog) Reconnected() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.states = append(n.states, "reconnected")
	return nil
}

func (n *navLog) covers() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.states...)
}

func (n *navLog) Remotes([]RemoteChoice, string) error { return nil }

func (n *navLog) Navigate(url string, _ bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.pages = append(n.pages, url)
	return nil
}

func (n *navLog) seen() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.pages...)
}

func keeperWith(answers ...connectAnswer) (*Keeper, *scriptedConnector, *navLog) {
	connector := &scriptedConnector{answers: answers}
	nav := &navLog{}
	keeper := NewKeeper(context.Background(), connector, nav, startPage)
	keeper.backoff = []time.Duration{time.Millisecond}
	keeper.patience = 0
	keeper.Opened(macID, "Work Mac", pageURL)
	return keeper, connector, nav
}

func TestKeeper_ADropReconnectsAndLeavesThePageAloneWhenTheAddressIsTheSame(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{page: pageURL})

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, 1, connector.count())
	require.Empty(t, nav.seen())
	require.Equal(t, []string{"reconnecting:Work Mac", "reconnected"}, nav.covers())
}

func TestKeeper_AReconnectThatGivesANewAddressReloadsThePage(t *testing.T) {
	keeper, _, nav := keeperWith(connectAnswer{page: freshPage})

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, []string{freshPage}, nav.seen())
	require.Equal(t, []string{"reconnecting:Work Mac"}, nav.covers())
}

func TestKeeper_ADropWhileTheAppIsAwayReconnectsAtOnceBecauseSigningNeedsNoPrompt(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{page: pageURL})

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, 1, connector.count())
	require.Empty(t, nav.seen())
}

func TestKeeper_AFailedReconnectGoesBackToTheStartPageOnceWithNoNoticeInIt(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{err: errors.New("the host did not answer")})

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, 1, connector.count())
	require.Equal(t, []string{startPage}, nav.seen())
	require.Equal(t, []string{"reconnecting:Work Mac"}, nav.covers())
}

func TestKeeper_AStrayDropOrACloseIsIgnored(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{page: pageURL})

	keeper.Dropped(otherID)
	keeper.Closed()
	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Zero(t, connector.count())
	require.Empty(t, nav.seen())
}

func TestKeeper_ADropWhileTheAppIsAwayKeepsRetryingUntilTheNetworkIsBack(t *testing.T) {
	keeper, connector, nav := keeperWith(
		connectAnswer{err: errors.New("no network")},
		connectAnswer{err: errors.New("no network")},
		connectAnswer{page: pageURL},
	)
	keeper.Foreground(false)

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, 3, connector.count())
	require.Empty(t, nav.seen())
	require.Equal(t, []string{"reconnecting:Work Mac", "reconnected"}, nav.covers())
}

func TestKeeper_ADropInFrontGivesUpOnlyAfterThePatienceIsSpent(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{err: errors.New("no network")})
	keeper.patience = 30 * time.Millisecond

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Greater(t, connector.count(), 1)
	require.Equal(t, []string{startPage}, nav.seen())
}

func TestKeeper_ComingToTheFrontRetriesAtOnceAndRestartsThePatience(t *testing.T) {
	var keeper *Keeper
	var connector *scriptedConnector
	var nav *navLog
	keeper, connector, nav = keeperWith(connectAnswer{err: errors.New("no network"), during: func() { keeper.Foreground(true) }}, connectAnswer{page: pageURL})
	keeper.patience = time.Hour
	keeper.backoff = []time.Duration{time.Hour}
	keeper.Foreground(false)

	keeper.Dropped(macID)
	keeper.running.Wait()

	require.Equal(t, 2, connector.count())
	require.Empty(t, nav.seen())
	require.Equal(t, []string{"reconnecting:Work Mac", "reconnected"}, nav.covers())
}

func TestKeeper_ARefusalThatRetryingCannotFixGoesToTheStartPageAtOnceEvenAway(t *testing.T) {
	for _, refusal := range []error{domain.ErrHostKeyChanged, domain.ErrKeyNotAuthorized, domain.ErrEngineNotRunning} {
		keeper, connector, nav := keeperWith(connectAnswer{err: refusal})
		keeper.Foreground(false)

		keeper.Dropped(macID)
		keeper.running.Wait()

		require.Equal(t, 1, connector.count(), refusal.Error())
		require.Equal(t, []string{startPage}, nav.seen(), refusal.Error())
	}
}

func TestKeeper_ClosingWhileItRetriesStopsTheRetries(t *testing.T) {
	keeper, connector, nav := keeperWith(connectAnswer{err: errors.New("no network")})
	keeper.backoff = []time.Duration{time.Hour}
	keeper.Foreground(false)

	keeper.Dropped(macID)
	eventually.Until(t, func() bool { return connector.count() == 1 }, time.Second, time.Millisecond)
	keeper.Closed()
	keeper.running.Wait()

	require.Equal(t, 1, connector.count())
	require.Empty(t, nav.seen())
}
