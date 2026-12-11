package talenttrees

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/talenttrees"
)

// fakeRepository is the unit-test stand-in for the sqlc repository: rows in the
// query's own order (classMask, tabNumber, row, column) so the folding is exercised
// without a database. SpellData answers the fixture rows whose id the service asked
// for, so the closure the service collected is observable in lastSpellIDs.
type fakeRepository struct {
	rows          []NodeRow
	spellRows     []gendb.ListSpellDataRow
	err           error
	lastClassMask int32
	lastLocale    string
	lastSpellIDs  []int32
	calls         int
	spellCalls    int
}

func (f *fakeRepository) Nodes(_ context.Context, classMask int32, locale string) ([]NodeRow, error) {
	f.calls++
	f.lastClassMask = classMask
	f.lastLocale = locale
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

func (f *fakeRepository) SpellData(_ context.Context, ids []int32) ([]SpellRow, error) {
	f.spellCalls++
	f.lastSpellIDs = ids
	if f.err != nil {
		return nil, f.err
	}
	want := make(map[int32]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []SpellRow
	for _, row := range f.spellRows {
		if want[row.ID] {
			out = append(out, row)
		}
	}
	return out, nil
}

// paladinRows is the 382 Holy tree (two nodes) and the 381 Retribution opener of
// the 383 Protection tree - three rows, two trees, in query order.
func paladinRows() []NodeRow {
	return []NodeRow{
		{
			TreeID: 382, ClassMask: 2, TabNumber: 0, TreeName: "Holy", TreeIcon: "spell_holy_holybolt",
			TalentID: 1431, Row: 0, Col: 0, TalentName: "Improved Holy Light", TalentIcon: "spell_holy_greaterholy",
			Ranks: []Rank{{SpellID: 20375, Description: "Reduces the mana cost of Holy Light by $s1%."}},
		},
		{
			TreeID: 382, ClassMask: 2, TabNumber: 0, TreeName: "Holy", TreeIcon: "spell_holy_holybolt",
			TalentID: 1432, Row: 0, Col: 1, ReqTalent: 1431, ReqRank: 0,
			TalentName: "Spiritual Focus", TalentIcon: "spell_holy_spiritualfocus",
			Ranks: []Rank{
				{SpellID: 20204, Description: "Reduces the pushback of your spells by $s1% when taking damage while casting Holy Light."},
				{SpellID: 20205, Description: "Reduces the pushback of your spells by $s1% when taking damage while casting Holy Light."},
			},
		},
		{
			TreeID: 381, ClassMask: 2, TabNumber: 2, TreeName: "Retribution", TreeIcon: "spell_holy_righteousfury",
			TalentID: 1451, Row: 0, Col: 1, ReqTalent: 1450, ReqRank: 4,
			TalentName: "Benediction", TalentIcon: "spell_holy_blessingofpower",
			Ranks: []Rank{{SpellID: 20252, Description: "Increases the radius of your Seal spells by $s1 yards."}},
		},
	}
}

func TestServiceFoldsTrees(t *testing.T) {
	repo := &fakeRepository{rows: paladinRows()}
	svc := NewService(repo)

	trees, err := svc.List(t.Context(), nil, "enUS")
	require.NoError(t, err)
	assert.Zero(t, repo.lastClassMask, "no filter asks with mask 0")

	require.Len(t, trees, 2)
	// Query order: classMask then tabNumber, so Holy (tab 0) before Retribution (tab 2).
	holy, retribution := trees[0], trees[1]

	assert.Equal(t, int32(382), holy.TreeID)
	assert.Equal(t, 2, holy.Class)
	assert.Equal(t, "Paladin", holy.ClassName)
	assert.Equal(t, 0, holy.Tab)
	assert.Equal(t, "Holy", holy.Name)
	assert.Equal(t, "spell_holy_holybolt", holy.Icon)
	assert.Equal(t, "paladin_1", holy.Image, "the art stem is class file + tab + 1")

	require.Len(t, holy.Talents, 2)
	first := holy.Talents[0]
	assert.Equal(t, int32(1431), first.ID)
	assert.Equal(t, 1, first.MaxRank, "the number of ranks is the length of the filled run")
	assert.Nil(t, first.Requires, "no prerequisite, no requires key")
	require.Len(t, first.Ranks, 1)
	assert.Equal(t, RankDTO{Rank: 1, SpellID: 20375, Description: "Reduces the mana cost of Holy Light by $s1%."}, first.Ranks[0])

	second := holy.Talents[1]
	// reqRank 0 points at a one-rank talent and is answered as rank 1.
	require.Len(t, second.Requires, 1)
	assert.Equal(t, RequireDTO{TalentID: 1431, Rank: 1}, second.Requires[0])
	require.Len(t, second.Ranks, 2)
	assert.Equal(t, 2, second.MaxRank)
	assert.Equal(t, RankDTO{Rank: 2, SpellID: 20205, Description: second.Ranks[0].Description}, second.Ranks[1])

	assert.Equal(t, int32(381), retribution.TreeID)
	assert.Equal(t, 2, retribution.Tab)
	assert.Equal(t, "paladin_3", retribution.Image)
	require.Len(t, retribution.Talents, 1)
	require.Len(t, retribution.Talents[0].Requires, 1)
	assert.Equal(t, RequireDTO{TalentID: 1450, Rank: 4}, retribution.Talents[0].Requires[0], "a real reqRank travels as is")
}

func TestServiceClassFilter(t *testing.T) {
	repo := &fakeRepository{}
	svc := NewService(repo)

	class := uint8(2)
	_, err := svc.List(t.Context(), &class, "enUS")
	require.NoError(t, err)
	assert.Equal(t, int32(2), repo.lastClassMask, "class 2 asks with the class bit")

	druid := uint8(11)
	_, err = svc.List(t.Context(), &druid, "enUS")
	require.NoError(t, err)
	assert.Equal(t, int32(1024), repo.lastClassMask)
}

// A tree whose mask the classes dictionary does not know (class 10, unused in
// WotLK) answers its raw bit without dictionary names - the general rule for codes
// outside the dictionaries.
func TestServiceUnknownClassMask(t *testing.T) {
	rows := []NodeRow{{TreeID: 1, ClassMask: 1 << 9, TabNumber: 0, TreeName: "Ghostly", TalentID: 1, Ranks: []Rank{{SpellID: 1}}}}
	svc := NewService(&fakeRepository{rows: rows})

	trees, err := svc.List(t.Context(), nil, "enUS")
	require.NoError(t, err)
	require.Len(t, trees, 1)
	assert.Equal(t, 10, trees[0].Class)
	assert.Empty(t, trees[0].ClassName)
	assert.Empty(t, trees[0].Image)
}

// spellData (05-spelldata.sql): a tree answers its rank spells closed over the
// $NNNN tokens of its descriptions - one hop, unknown ids drop out of the map, and
// all trees' ids go into one repository read.
func TestServiceSpellDataClosure(t *testing.T) {
	rows := []NodeRow{
		{TreeID: 201, ClassMask: 128, TabNumber: 0, TreeName: "Arcane", TalentID: 1,
			Ranks: []Rank{{SpellID: 10060, Description: "Haste by $s1%, mana cost by $s2%, lasts $d; state from $67s1, silence $7001d."}}},
		{TreeID: 201, ClassMask: 128, TabNumber: 0, TreeName: "Arcane", TalentID: 2,
			Ranks: []Rank{{SpellID: 11908, Description: "Uses ${$53817m1}, and a dangling reference $99999s1."}}},
		{TreeID: 202, ClassMask: 128, TabNumber: 1, TreeName: "Fire", TalentID: 3,
			Ranks: []Rank{{SpellID: 11113, Description: "no id tokens here, only $s1 and $d"}}},
	}
	spellRows := []gendb.ListSpellDataRow{
		{ID: 10060, DurationMs: 15000, Procchance: 101, Effect1basepoints: 19, Effect2basepoints: -21},
		{ID: 67, Effect1id: 6, Effect1basepoints: 3},
		{ID: 7001, DurationMs: 5000},
		{ID: 53817, Effect1miscvalue: 40, Effect1chaintarget: 2},
		{ID: 11908},
		{ID: 11113, DurationMs: 8000},
		// never asked: neither a rank spell nor referenced - it must not leak into a map
		{ID: 424242, DurationMs: 999999},
	}
	repo := &fakeRepository{rows: rows, spellRows: spellRows}
	svc := NewService(repo)

	trees, err := svc.List(t.Context(), nil, "enUS")
	require.NoError(t, err)
	require.Len(t, trees, 2)
	assert.Equal(t, 1, repo.spellCalls, "one read for all trees")
	assert.Equal(t, []int32{67, 7001, 10060, 11113, 11908, 53817, 99999}, repo.lastSpellIDs,
		"rank spells plus the token closure, sorted; the dangling 99999 is asked but has no row")

	arcane, fire := trees[0], trees[1]
	assert.Equal(t, []string{"10060", "11908", "53817", "67", "7001"}, keysOf(t, arcane.SpellData),
		"rank spells and closure ids as decimal keys, unknown ids dropped")
	assert.Equal(t, []string{"11113"}, keysOf(t, fire.SpellData), "the other tree only answers its own spells")

	pi := arcane.SpellData["10060"]
	assert.Equal(t, int32(15000), pi.DurationMs, "the join resolved durationId to baseTime")
	assert.Equal(t, int32(101), pi.ProcChance)
	require.Len(t, pi.Effects, 3, "the three slots keep their fixed place")
	assert.Equal(t, int32(19), pi.Effects[0].BasePoints, "the stored minus-one offset travels unapplied")
	assert.Equal(t, int32(-21), pi.Effects[1].BasePoints)
	assert.Nil(t, pi.Effects[0].RadiusYards, "no radius row, no radius key")
	assert.Equal(t, int32(40), arcane.SpellData["53817"].Effects[0].MiscValue)
	assert.Equal(t, int32(8000), fire.SpellData["11113"].DurationMs)
}

func keysOf(t *testing.T, m map[string]SpellDataDTO) []string {
	t.Helper()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// The JSON shape of one effect row: fixed three slots, radius only with a radius
// row, radiusMaxYards only when the row spans a range.
func TestSpellDataJSONShape(t *testing.T) {
	row := gendb.ListSpellDataRow{
		ID: 12323, DurationMs: 6000,
		Effect1id: 6, Effect1basepoints: 4,
		Radius1Min: sql.NullFloat64{Float64: 10, Valid: true}, Radius1Max: sql.NullFloat64{Float64: 10, Valid: true},
		Effect2id:  3,
		Radius2Min: sql.NullFloat64{Float64: 5, Valid: true}, Radius2Max: sql.NullFloat64{Float64: 12, Valid: true},
	}
	raw, err := json.Marshal(spellDataOf(row))
	require.NoError(t, err)
	encoded := string(raw)
	assert.Contains(t, encoded, `"durationMs":6000`)
	assert.Contains(t, encoded, `"radiusYards":10`)
	assert.Contains(t, encoded, `"radiusMaxYards":12`, "a ranging radius row answers both ends")
	assert.NotContains(t, encoded, `"radiusMaxYards":10`, "min == max answers one number")
	assert.Contains(t, encoded, `"effectId":0`, "the empty third slot keeps its place")

	empty := spellDataOf(gendb.ListSpellDataRow{ID: 1})
	raw, err = json.Marshal(empty)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "radiusYards", "no radius row, no radius key")
}

func TestServiceError(t *testing.T) {
	svc := NewService(&fakeRepository{err: assertAnError{}})
	_, err := svc.List(t.Context(), nil, "enUS")
	assert.Error(t, err)
}

type assertAnError struct{}

func (assertAnError) Error() string { return "database is down" }

func TestParseClassFilter(t *testing.T) {
	class, err := ParseClassFilter(url.Values{})
	require.NoError(t, err)
	assert.Nil(t, class, "no parameter means no filter")

	class, err = ParseClassFilter(url.Values{"class": {""}})
	require.NoError(t, err)
	assert.Nil(t, class, "an empty value means no filter too")

	class, err = ParseClassFilter(url.Values{"class": {"2"}})
	require.NoError(t, err)
	require.NotNil(t, class)
	assert.Equal(t, uint8(2), *class)

	// class 10 is a valid id in the 1..11 range that names no tree: it parses and
	// answers empty, like race=9 in the character list.
	class, err = ParseClassFilter(url.Values{"class": {"10"}})
	require.NoError(t, err)
	require.NotNil(t, class)
	assert.Equal(t, uint8(10), *class)

	for _, raw := range []string{"0", "99", "-1", "abc", "2.5"} {
		_, err := ParseClassFilter(url.Values{"class": {raw}})
		assert.Errorf(t, err, "class %q must be rejected", raw)
	}
}

// The repository fold: NULL wrappers unwrapped, the head-first rank run cut at the
// first zero spell, five LEFT JOIN misses (rankN = 0) never read.
func TestNodeRowFold(t *testing.T) {
	row := gendb.ListTalentTreeNodesRow{
		TreeID: 382, ClassMask: 2, TabNumber: 0,
		Rank1: 20204, Rank2: 20205, Rank3: 0, Rank4: 0, Rank5: 0,
	}
	row.Description1.String = "first"
	row.Description2.String = "second"
	node := nodeRow(row)
	require.Len(t, node.Ranks, 2)
	assert.Equal(t, Rank{SpellID: 20204, Description: "first"}, node.Ranks[0])
	assert.Equal(t, Rank{SpellID: 20205, Description: "second"}, node.Ranks[1])
}
