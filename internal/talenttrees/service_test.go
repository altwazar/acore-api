package talenttrees

import (
	"context"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "acore-api/db/gen/talenttrees"
)

// fakeRepository is the unit-test stand-in for the sqlc repository: rows in the
// query's own order (classMask, tabNumber, row, column) so the folding is exercised
// without a database.
type fakeRepository struct {
	rows          []NodeRow
	err           error
	lastClassMask int32
	calls         int
}

func (f *fakeRepository) Nodes(_ context.Context, classMask int32) ([]NodeRow, error) {
	f.calls++
	f.lastClassMask = classMask
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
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

	trees, err := svc.List(t.Context(), nil)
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
	_, err := svc.List(t.Context(), &class)
	require.NoError(t, err)
	assert.Equal(t, int32(2), repo.lastClassMask, "class 2 asks with the class bit")

	druid := uint8(11)
	_, err = svc.List(t.Context(), &druid)
	require.NoError(t, err)
	assert.Equal(t, int32(1024), repo.lastClassMask)
}

// A tree whose mask the classes dictionary does not know (class 10, unused in
// WotLK) answers its raw bit without dictionary names - the general rule for codes
// outside the dictionaries.
func TestServiceUnknownClassMask(t *testing.T) {
	rows := []NodeRow{{TreeID: 1, ClassMask: 1 << 9, TabNumber: 0, TreeName: "Ghostly", TalentID: 1, Ranks: []Rank{{SpellID: 1}}}}
	svc := NewService(&fakeRepository{rows: rows})

	trees, err := svc.List(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, trees, 1)
	assert.Equal(t, 10, trees[0].Class)
	assert.Empty(t, trees[0].ClassName)
	assert.Empty(t, trees[0].Image)
}

func TestServiceError(t *testing.T) {
	svc := NewService(&fakeRepository{err: assertAnError{}})
	_, err := svc.List(t.Context(), nil)
	assert.Error(t, err)
}

type assertAnError struct{}

func (assertAnError) Error() string { return "база легла" }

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
