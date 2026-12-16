package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStore_ARowAndEventsWithATitleAndPropsTodaysRulesWouldRefuseStillReadAndTheRosterOpens(t *testing.T) {
	path := newPath(t)
	db := emptyDatabase(t, path)
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO personas(id, name, role, brief, look, dismissed_at, position, title, desk_props) VALUES
			('erlich', 'Erlich', 'host', '', '', '', 1, '', ''),
			('dinesh', 'Dinesh', 'builder', '', '', '', 2, 'Ωmega lead', 'plant,mug,lamp,figurine,frame,stickers,books,telescope,Not A Slug,plant'),
			('gilfoyle', 'Gilfoyle', 'reviewer', '', '', '', 3, '  padded 🎉 title  ', '');
		INSERT INTO events(seq, type, v, at, payload, prev_hash, hash) VALUES
			(1, 'persona.title_set', 1, '2026-12-01T00:00:00Z', '{"persona_id":"dinesh","title":"Ωmega lead"}', '', 'h1'),
			(2, 'persona.props_set', 1, '2026-12-01T00:00:01Z', '{"persona_id":"dinesh","props":["plant","telescope","Not A Slug"]}', '', 'h2'),
			(3, 'persona.title_set', 1, '2026-12-01T00:00:02Z', '{"persona_id":"gilfoyle","title":"a\u202eb"}', '', 'h3')`)
	require.NoError(t, err)

	s := open(t, path)
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err, "one title the rules refuse today does not break the roster read")
	byID := map[string][]string{}
	titles := map[string]string{}
	for _, p := range snap.Personas {
		byID[p.ID().String()] = p.DeskProps().IDs()
		titles[p.ID().String()] = p.JobTitle().String()
	}
	require.Equal(t, "Ωmega lead", titles["dinesh"])
	require.Equal(t, []string{"plant", "mug", "lamp", "figurine", "frame", "stickers", "books", "telescope"}, byID["dinesh"], "an id this build does not know is kept and a bad one is dropped")
	require.Equal(t, "padded 🎉 title", titles["gilfoyle"])

	got, err := s.Get(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Equal(t, "Ωmega lead", got.JobTitle().String())

	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err, "the event log still reads")
	require.Len(t, entries, 3)
}
