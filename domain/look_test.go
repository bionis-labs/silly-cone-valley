package domain_test

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func plainLook() domain.LookParts {
	return domain.LookParts{Skin: "#d9b08c", Hair: "#5a5f6b", Style: "part", Shirt: "#8a8f9c"}
}

func fullLook() domain.LookParts {
	return domain.LookParts{
		Skin: "#F0D6C2", Hair: "#8FB4D9", Hair2: "#2F5D9A", Style: "long", Shirt: "#EEF1F8", Outfit: "ziphoodie", Pattern: "stripes",
		Accent: "#E07A5F", Under: "#B4BCCB", Bottom: "skirt", Pants: "#2D3552", Shoes: "#E8E8EE", Frame: "#D8DEE8", Beard: "#3A2A22",
		Accessories: []string{"headset", "freckles", "glasses"},
	}
}

func mustLook(t *testing.T, parts domain.LookParts) domain.Look {
	t.Helper()
	look, err := domain.ParseLook(parts)
	require.NoError(t, err)
	return look
}

func TestParseLook_KeepsEveryFieldAndStoresColoursInLowerCase(t *testing.T) {
	got := mustLook(t, fullLook()).Parts()
	want := domain.LookParts{
		Skin: "#f0d6c2", Hair: "#8fb4d9", Hair2: "#2f5d9a", Style: "long", Shirt: "#eef1f8", Outfit: "ziphoodie", Pattern: "stripes",
		Accent: "#e07a5f", Under: "#b4bccb", Bottom: "skirt", Pants: "#2d3552", Shoes: "#e8e8ee", Frame: "#d8dee8", Beard: "#3a2a22",
		Accessories: []string{"glasses", "headset", "freckles"},
	}
	require.Equal(t, want, got)
}

func TestParseLook_AccessoriesAreKeptInThePiecesListOrderSoTheOrderTheyWereTickedInIsNotAChange(t *testing.T) {
	a, b := plainLook(), plainLook()
	a.Accessories = []string{"freckles", "headset", "glasses"}
	b.Accessories = []string{"glasses", "freckles", "headset"}

	lookA, lookB := mustLook(t, a), mustLook(t, b)

	require.Equal(t, []string{"glasses", "headset", "freckles"}, lookA.Parts().Accessories)
	require.True(t, lookA.Equal(lookB))
}

func TestParseLook_TheFourRequiredFieldsAloneMakeALook(t *testing.T) {
	look := mustLook(t, plainLook())
	require.False(t, look.IsZero())
	parts := look.Parts()
	require.Empty(t, parts.Outfit)
	require.Empty(t, parts.Hair2)
	require.Empty(t, parts.Accessories)
}

func TestParseLook_ATrimmedColourIsAccepted(t *testing.T) {
	parts := plainLook()
	parts.Skin = "  #D9B08C "
	require.Equal(t, "#d9b08c", mustLook(t, parts).Parts().Skin)
}

func TestParseLook_RefusesWithASentenceThatNamesTheFieldAtFault(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.LookParts)
		want   string
	}{
		{"skin missing", func(p *domain.LookParts) { p.Skin = "" }, "Skin colour is needed."},
		{"hair missing", func(p *domain.LookParts) { p.Hair = "" }, "Hair colour is needed."},
		{"shirt missing", func(p *domain.LookParts) { p.Shirt = "" }, "Shirt colour is needed."},
		{"style missing", func(p *domain.LookParts) { p.Style = "" }, "Hair style is needed."},
		{"skin bad", func(p *domain.LookParts) { p.Skin = "peach" }, "Skin colour must look like #aabbcc."},
		{"hair short", func(p *domain.LookParts) { p.Hair = "#abc" }, "Hair colour must look like #aabbcc."},
		{"second hair no hash", func(p *domain.LookParts) { p.Hair2 = "aabbcc" }, "Second hair colour must look like #aabbcc."},
		{"shirt not hex", func(p *domain.LookParts) { p.Shirt = "#gg0000" }, "Shirt colour must look like #aabbcc."},
		{"accent alpha", func(p *domain.LookParts) { p.Accent = "#aabbccdd" }, "Accent colour must look like #aabbcc."},
		{"under bad", func(p *domain.LookParts) { p.Under = "red" }, "Under-layer colour must look like #aabbcc."},
		{"pants bad", func(p *domain.LookParts) { p.Pants = "#12345" }, "Trousers colour must look like #aabbcc."},
		{"shoes bad", func(p *domain.LookParts) { p.Shoes = "#12345z" }, "Shoe colour must look like #aabbcc."},
		{"frame bad", func(p *domain.LookParts) { p.Frame = "rgb(1,2,3)" }, "Frame colour must look like #aabbcc."},
		{"beard bad", func(p *domain.LookParts) { p.Beard = "#" }, "Beard colour must look like #aabbcc."},
		{"style unknown", func(p *domain.LookParts) { p.Style = "mohican" }, `Hair style "mohican" is not one the figure has.`},
		{"outfit unknown", func(p *domain.LookParts) { p.Outfit = "tuxedo" }, `Outfit "tuxedo" is not one the figure has.`},
		{"pattern unknown", func(p *domain.LookParts) { p.Pattern = "dots" }, `Pattern "dots" is not one the figure has.`},
		{"bottom unknown", func(p *domain.LookParts) { p.Bottom = "kilt" }, `Bottom "kilt" is not one the figure has.`},
		{"style case matters", func(p *domain.LookParts) { p.Style = "Part" }, `Hair style "Part" is not one the figure has.`},
		{"accessory unknown", func(p *domain.LookParts) { p.Accessories = []string{"jetpack"} }, `Accessory "jetpack" is not one the figure has.`},
		{"accessory legacy hoodie", func(p *domain.LookParts) { p.Accessories = []string{"hoodie"} }, `Accessory "hoodie" is not one the figure has.`},
		{"accessory legacy blazer", func(p *domain.LookParts) { p.Accessories = []string{"blazer"} }, `Accessory "blazer" is not one the figure has.`},
		{"accessory twice", func(p *domain.LookParts) { p.Accessories = []string{"watch", "tie", "watch"} }, `Accessory "watch" is listed twice.`},
		{"too many accessories", func(p *domain.LookParts) { p.Accessories = domain.LookAccessories()[:domain.MaxLookAccessories+1] }, "Pick at most " + strconv.Itoa(domain.MaxLookAccessories) + " accessories."},
		{"unknown value is cut short", func(p *domain.LookParts) { p.Style = strings.Repeat("x", 100) }, `Hair style "` + strings.Repeat("x", 24) + `..." is not one the figure has.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := plainLook()
			tt.change(&parts)
			_, err := domain.ParseLook(parts)
			require.ErrorIs(t, err, domain.ErrInvalid)
			ve, ok := errors.AsType[*domain.ValidationError](err)
			require.True(t, ok)
			require.Equal(t, "look", ve.Field)
			require.Equal(t, tt.want, ve.Reason)
		})
	}
}

func TestParseLook_AllowsTheMostAccessoriesAndNoMore(t *testing.T) {
	parts := plainLook()
	parts.Accessories = domain.LookAccessories()[:domain.MaxLookAccessories]
	require.Len(t, mustLook(t, parts).Parts().Accessories, domain.MaxLookAccessories)
}

func TestParseLook_TheInputIsNotKeptByReference(t *testing.T) {
	parts := plainLook()
	parts.Accessories = []string{"watch"}
	look := mustLook(t, parts)
	parts.Accessories[0] = "tie"
	got := look.Parts()
	require.Equal(t, []string{"watch"}, got.Accessories)
	got.Accessories[0] = "tie"
	require.Equal(t, []string{"watch"}, look.Parts().Accessories)
}

func TestLook_TheZeroValueIsNoLookAndEqualityIsByValue(t *testing.T) {
	var none domain.Look
	require.True(t, none.IsZero())
	require.True(t, none.Equal(domain.Look{}))
	a, b := mustLook(t, fullLook()), mustLook(t, fullLook())
	require.True(t, a.Equal(b))
	require.False(t, a.Equal(none))
	changed := fullLook()
	changed.Accessories = []string{"headset"}
	require.False(t, a.Equal(mustLook(t, changed)))
}

func piecesGolden(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("testdata/look_pieces.txt")
	require.NoError(t, err, "run: node scripts/look-pieces.mjs --write")
	pieces := map[string][]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		kind, id, ok := strings.Cut(line, " ")
		require.True(t, ok, "bad line %q in testdata/look_pieces.txt", line)
		pieces[kind] = append(pieces[kind], id)
	}
	return pieces
}

const piecesHint = "testdata/look_pieces.txt is generated from LOOK in frontend/src/voxel.js. After changing voxel.js run `node scripts/look-pieces.mjs --write`, then add the new ids to the lists at the top of domain/look.go."

func TestLookPieces_TheEngineKnowsExactlyThePiecesTheFigureCanWear(t *testing.T) {
	golden := piecesGolden(t)
	require.Equal(t, golden["style"], domain.LookStyles(), piecesHint)
	require.Equal(t, golden["outfit"], domain.LookOutfits(), piecesHint)
	require.Equal(t, golden["pattern"], domain.LookPatterns(), piecesHint)
	require.Equal(t, golden["bottom"], domain.LookBottoms(), piecesHint)
	require.Equal(t, golden["accessory"], domain.LookAccessories(), piecesHint)
	require.Equal(t, []string{strconv.Itoa(domain.MaxLookAccessories)}, golden["max_accessories"], piecesHint)
}

func TestLookPieces_ParseLookAcceptsEveryListedIdAndNothingElse(t *testing.T) {
	golden := piecesGolden(t)
	accepts := func(change func(*domain.LookParts, string), id string) bool {
		parts := plainLook()
		change(&parts, id)
		_, err := domain.ParseLook(parts)
		return err == nil
	}
	kinds := map[string]func(*domain.LookParts, string){
		"style":     func(p *domain.LookParts, id string) { p.Style = id },
		"outfit":    func(p *domain.LookParts, id string) { p.Outfit = id },
		"pattern":   func(p *domain.LookParts, id string) { p.Pattern = id },
		"bottom":    func(p *domain.LookParts, id string) { p.Bottom = id },
		"accessory": func(p *domain.LookParts, id string) { p.Accessories = []string{id} },
	}
	for kind, change := range kinds {
		require.NotEmpty(t, golden[kind], kind)
		for _, id := range golden[kind] {
			require.True(t, accepts(change, id), "%s %q is listed and must be accepted. %s", kind, id, piecesHint)
		}
		for _, other := range []string{"nope", "", strings.ToUpper(golden[kind][0]), golden[kind][0] + "x"} {
			if other == "" && kind != "style" {
				continue
			}
			require.False(t, accepts(change, other), "%s %q is not listed and must be refused", kind, other)
		}
	}
	for _, legacy := range []string{"hoodie", "blazer"} {
		require.False(t, slices.Contains(golden["accessory"], legacy))
		require.False(t, accepts(kinds["accessory"], legacy))
	}
}

func TestPersona_SetLookOnACustomPersonaWritesOneEventAndClearsWithTheZeroLook(t *testing.T) {
	_, celeste := withCeleste(t)
	require.True(t, celeste.Look().IsZero())

	look := mustLook(t, fullLook())
	styled, events, err := celeste.SetLook(look, teamAt)
	require.NoError(t, err)
	require.True(t, styled.Look().Equal(look))
	require.Equal(t, []domain.Event{domain.PersonaLookSet{PersonaID: "celeste", Look: look, At: teamAt}}, events)
	require.True(t, celeste.Look().IsZero(), "the original is not changed")

	_, again, err := styled.SetLook(mustLook(t, fullLook()), teamAt)
	require.NoError(t, err)
	require.Empty(t, again, "the same look writes nothing")

	cleared, events, err := styled.SetLook(domain.Look{}, teamAt)
	require.NoError(t, err)
	require.True(t, cleared.Look().IsZero())
	require.Equal(t, []domain.Event{domain.PersonaLookSet{PersonaID: "celeste", At: teamAt}}, events)

	_, none, err := celeste.SetLook(domain.Look{}, teamAt)
	require.NoError(t, err)
	require.Empty(t, none, "clearing no look writes nothing")
}

func TestPersona_TheSameAccessoriesInAnotherOrderWriteNoEvent(t *testing.T) {
	_, celeste := withCeleste(t)
	first := plainLook()
	first.Accessories = []string{"headset", "freckles"}
	again := plainLook()
	again.Accessories = []string{"freckles", "headset"}
	styled, _, err := celeste.SetLook(mustLook(t, first), teamAt)
	require.NoError(t, err)

	_, events, err := styled.SetLook(mustLook(t, again), teamAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestPersona_EveryoneCanBeDressedTheCastTheHostACustomPersonaAndSomeoneSentHome(t *testing.T) {
	look := mustLook(t, fullLook())
	cast := domain.Cast()
	sentHome, _ := cast[1].GoHome(teamAt)
	_, custom := withCeleste(t)
	everyone := append(slices.Clone(cast), custom, sentHome)
	for _, p := range everyone {
		styled, events, err := p.SetLook(look, teamAt)
		require.NoError(t, err, p.ID())
		require.True(t, styled.Look().Equal(look), p.ID())
		require.Equal(t, []domain.Event{domain.PersonaLookSet{PersonaID: p.ID(), Look: look, At: teamAt}}, events, p.ID())
		require.True(t, p.Look().IsZero(), "the original is not changed")
		require.Equal(t, p.Dismissed(), styled.Dismissed(), "dressing someone does not bring them back or send them home")
		back, events, err := styled.SetLook(domain.Look{}, teamAt)
		require.NoError(t, err, p.ID())
		require.True(t, back.Look().IsZero(), p.ID())
		require.Equal(t, []domain.Event{domain.PersonaLookSet{PersonaID: p.ID(), At: teamAt}}, events, p.ID())
	}
}

func TestPersona_DressingThenSendingHomeThenHiringBackKeepsTheLook(t *testing.T) {
	look := mustLook(t, fullLook())
	styled, _, err := domain.Cast()[1].SetLook(look, teamAt)
	require.NoError(t, err)
	home, _ := styled.GoHome(teamAt)
	require.True(t, home.Look().Equal(look))
	back, _ := home.Rehire(teamAt)
	require.True(t, back.Look().Equal(look))
}

func TestPersona_ALookSurvivesASnapshotRestore(t *testing.T) {
	_, celeste := withCeleste(t)
	styled, _, err := celeste.SetLook(mustLook(t, fullLook()), teamAt)
	require.NoError(t, err)
	restored, err := domain.RestorePersona(styled.Snapshot())
	require.NoError(t, err)
	require.True(t, restored.Look().Equal(styled.Look()))
}

func TestRestoreLook_ReadsAStoredLookWhosePiecesThisBinaryDoesNotKnowAndKeepsThem(t *testing.T) {
	stored := plainLook()
	stored.Outfit = "tuxedo"
	stored.Style = "braid"
	stored.Pattern = "dots"
	stored.Bottom = "kilt"
	stored.Accessories = []string{"halo", "headset", "halo", "glasses"}

	look, err := domain.RestoreLook(stored)

	require.NoError(t, err)
	got := look.Parts()
	require.Equal(t, "tuxedo", got.Outfit)
	require.Equal(t, "braid", got.Style)
	require.Equal(t, "dots", got.Pattern)
	require.Equal(t, "kilt", got.Bottom)
	require.Equal(t, []string{"glasses", "headset", "halo"}, got.Accessories, "known pieces in list order, an unknown one kept, a repeat dropped")
	_, err = domain.ParseLook(stored)
	require.ErrorIs(t, err, domain.ErrInvalid, "a command still checks the list")
}

func TestLook_ACelesteLookInTheWavyStyleSurvivesAParseAndARestore(t *testing.T) {
	parts := plainLook()
	parts.Style = "wavy"
	parts.Outfit = "trackjacket"
	parts.Accessories = []string{"headset", "mic", "emblem", "freckles"}

	parsed := mustLook(t, parts)
	restored, err := domain.RestoreLook(parsed.Parts())

	require.NoError(t, err)
	require.Equal(t, "wavy", restored.Parts().Style)
	require.True(t, restored.Equal(parsed))
}

func TestRestoreLook_StillRefusesAShapeNoStoredLookCouldHave(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.LookParts)
	}{
		{"missing skin", func(p *domain.LookParts) { p.Skin = "" }},
		{"bad colour", func(p *domain.LookParts) { p.Hair = "blue" }},
		{"missing style", func(p *domain.LookParts) { p.Style = "" }},
		{"id with markup", func(p *domain.LookParts) { p.Outfit = `"><img src=x>` }},
		{"id too long", func(p *domain.LookParts) { p.Pattern = strings.Repeat("a", 33) }},
		{"id in capitals", func(p *domain.LookParts) { p.Accessories = []string{"Headset"} }},
		{"far too many accessories", func(p *domain.LookParts) { p.Accessories = make([]string, 65) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := plainLook()
			tt.change(&parts)
			_, err := domain.RestoreLook(parts)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestParseLook_ASplitAndASecondBeardColourAreKeptAndCheckedLikeTheOtherPieces(t *testing.T) {
	parts := plainLook()
	parts.Hair2, parts.HairSplit, parts.Beard, parts.Beard2, parts.BeardSplit = "#2F5D9A", "lr", "#3A2A22", "#E8E8EE", "mixed"
	got := mustLook(t, parts).Parts()
	require.Equal(t, "lr", got.HairSplit)
	require.Equal(t, "#e8e8ee", got.Beard2)
	require.Equal(t, "mixed", got.BeardSplit)

	parts.HairSplit = "diagonal"
	_, err := domain.ParseLook(parts)
	require.ErrorContains(t, err, `Hair split "diagonal" is not one the figure has.`)
	parts.HairSplit, parts.Beard2 = "lr", "e8e8ee"
	_, err = domain.ParseLook(parts)
	require.ErrorContains(t, err, "Second beard colour must look like #aabbcc.")
}

func TestParseLook_AnAccessoryColourIsKeptOnlyForAnAccessoryThatIsOn(t *testing.T) {
	parts := plainLook()
	parts.Accessories = []string{"tie", "catears"}
	parts.AccessoryColours = map[string]string{"tie": "#AABBCC", "scarf": "#112233"}
	look := mustLook(t, parts)
	require.Equal(t, map[string]string{"tie": "#aabbcc"}, look.Parts().AccessoryColours)

	parts.AccessoryColours = map[string]string{"tie": "red"}
	_, err := domain.ParseLook(parts)
	require.ErrorContains(t, err, `The colour of accessory "tie" must look like #aabbcc.`)

	restored, err := domain.RestoreLook(domain.LookParts{Skin: "#f0d6c2", Hair: "#2a1810", Style: "bob", Shirt: "#4fb0a6", Accessories: []string{"tie"}, AccessoryColours: map[string]string{"tie": "red"}})
	require.NoError(t, err)
	require.Empty(t, restored.Parts().AccessoryColours)

	other := look.Parts()
	other.AccessoryColours = map[string]string{"tie": "#000000"}
	require.False(t, look.Equal(mustLook(t, other)))
}
