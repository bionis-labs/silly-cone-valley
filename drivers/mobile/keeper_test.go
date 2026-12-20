//go:build !android

package mobile

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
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
	page string
	err  error
}

func (c *scriptedConnector) Connect(context.Context, domain.HostID) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	answer := c.answers[min(c.calls, len(c.answers)-1)]
	c.calls++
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
