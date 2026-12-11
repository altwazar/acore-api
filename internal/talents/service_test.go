package talents

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// kelesRows is the shape of the 2507 fixture (04-verify-fixtures.sql, 5): a paladin
// with two builds, three rows of specMask 3 that belong to both builds, and talent
// 1407 learned at rank 5 in build 1 (spell 20105) and rank 1 in build 2 (spell
// 20101). The rows arrive ordered by (tab, row, col); only a subset is listed -
// the points are the unit's own arithmetic, the real 28/13 sums are the integration
// test's job.
func kelesRows() []TalentRow {
	return []TalentRow{
		{Spell: 20208, SpecMask: 3, TalentID: 1432, Tab: 0, TalentRow: 0, TalentCol: 1, Rank: 5, MaxRank: 5},
		{Spell: 20239, SpecMask: 2, TalentID: 1444, Tab: 0, TalentRow: 1, TalentCol: 0, Rank: 3, MaxRank: 3},
		{Spell: 20266, SpecMask: 1, TalentID: 2185, Tab: 1, TalentRow: 0, TalentCol: 2, Rank: 5, MaxRank: 5},
		{Spell: 20096, SpecMask: 2, TalentID: 1629, Tab: 1, TalentRow: 1, TalentCol: 2, Rank: 1, MaxRank: 5},
		{Spell: 20105, SpecMask: 1, TalentID: 1407, Tab: 2, TalentRow: 0, TalentCol: 2, Rank: 5, MaxRank: 5},
		{Spell: 20101, SpecMask: 2, TalentID: 1407, Tab: 2, TalentRow: 0, TalentCol: 2, Rank: 1, MaxRank: 5},
	}
}

func kelesOwner() Owner {
	return Owner{ID: 2507, Name: "Keles", Class: 2, TalentGroupsCount: 2, ActiveTalentGroup: 1}
}

// TestServiceDualBuild checks the split: the build order, the specMask 3 rows copied
// into both builds, points as the sum of ranks, trees opened in tab order, and the
// active flag on the group the character stands in.
func TestServiceDualBuild(t *testing.T) {
	repo := &fakeRepository{owner: kelesOwner(), found: true, talents: kelesRows()}
	svc := NewService(repo)

	data, found, err := svc.GetByID(t.Context(), 2507)
	require.NoError(t, err)
	require.True(t, found)

	assert.Equal(t, 2, data.Class)
	assert.Equal(t, "Paladin", data.ClassName)
	assert.True(t, data.HasSecondBuild)
	require.NotNil(t, data.ActiveSpec)
	assert.Equal(t, 2, *data.ActiveSpec, "activeTalentGroup 1 + 1 is the TAB_2 bit")

	require.Len(t, data.Specs, 2)
	first, second := data.Specs[0], data.Specs[1]

	assert.Equal(t, 1, first.Spec)
	assert.False(t, first.Active)
	// 20208 (5, shared) + 20266 (5) + 20105 (5).
	assert.Equal(t, 15, first.Points)
	require.Len(t, first.Trees, 3)
	assert.Equal(t, []int{0, 1, 2}, []int{first.Trees[0].Tab, first.Trees[1].Tab, first.Trees[2].Tab})
	assert.Equal(t, []int{5, 5, 5}, []int{first.Trees[0].Points, first.Trees[1].Points, first.Trees[2].Points})
	require.Len(t, first.Trees[0].Talents, 1)
	assert.Equal(t, TalentDTO{TalentID: 1432, SpellID: 20208, Rank: 5, MaxRank: 5}, first.Trees[0].Talents[0])

	assert.Equal(t, 2, second.Spec)
	assert.True(t, second.Active)
	// 20208 (5, shared) + 20239 (3) + 20096 (1) + 20101 (1).
	assert.Equal(t, 10, second.Points)
	require.Len(t, second.Trees, 3)
	assert.Equal(t, []int{8, 1, 1}, []int{second.Trees[0].Points, second.Trees[1].Points, second.Trees[2].Points})

	// The same talent id at different ranks in the two builds answers its own spell
	// and rank in each.
	assert.Equal(t, TalentDTO{TalentID: 1407, SpellID: 20105, Rank: 5, MaxRank: 5}, first.Trees[2].Talents[0])
	assert.Equal(t, TalentDTO{TalentID: 1407, SpellID: 20101, Rank: 1, MaxRank: 5}, second.Trees[2].Talents[0])
}

// A single-build character (one talent group, the value the whole roster carries
// outside 2507): one spec, activeSpec absent, and spec 1 active.
func TestServiceSingleBuild(t *testing.T) {
	owner := Owner{ID: 346, Name: "Theluris", Class: 6, TalentGroupsCount: 1, ActiveTalentGroup: 0}
	repo := &fakeRepository{
		owner: owner, found: true,
		talents: []TalentRow{
			{Spell: 55095, SpecMask: 1, TalentID: 2185, Tab: 1, Rank: 5, MaxRank: 5},
		},
	}
	svc := NewService(repo)

	data, found, err := svc.GetByID(t.Context(), 346)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "DeathKnight", data.ClassName)
	assert.False(t, data.HasSecondBuild)
	assert.Nil(t, data.ActiveSpec, "one talent group says nothing about an active one")
	require.Len(t, data.Specs, 1)
	assert.Equal(t, 1, data.Specs[0].Spec)
	assert.True(t, data.Specs[0].Active, "the only build is the one the character stands in")
	assert.Equal(t, 5, data.Specs[0].Points)
}

// A character that has learned nothing is found and answers an empty specs array -
// not a 404 and not a missing field (the plan decision: unlike the card block, the
// list rules the answer here).
func TestServiceEmptyTalents(t *testing.T) {
	repo := &fakeRepository{owner: Owner{ID: 506, Name: "Fresh", Class: 1, TalentGroupsCount: 1}, found: true}
	svc := NewService(repo)

	data, found, err := svc.GetByID(t.Context(), 506)
	require.NoError(t, err)
	require.True(t, found)
	assert.NotNil(t, data.Specs)
	assert.Empty(t, data.Specs)
}

func TestServiceNotFoundAndFailure(t *testing.T) {
	svc := NewService(&fakeRepository{found: false})
	_, found, err := svc.GetByID(t.Context(), 999999)
	require.NoError(t, err)
	assert.False(t, found)

	_, found, err = svc.GetByName(t.Context(), "Nobody")
	require.NoError(t, err)
	assert.False(t, found)

	broken := NewService(&fakeRepository{owner: Owner{ID: 1}, found: true, talentsErr: errors.New("database is down")})
	_, found, err = broken.GetByID(t.Context(), 1)
	require.Error(t, err)
	assert.False(t, found)
}

func TestParsePath(t *testing.T) {
	for _, raw := range []string{"0", "-5", "abc", "2507abc", "9999999999999"} {
		_, err := ParsePathID(raw)
		assert.Errorf(t, err, "id %q must be rejected", raw)
	}
	id, err := ParsePathID("2507")
	require.NoError(t, err)
	assert.Equal(t, int32(2507), id)

	for _, raw := range []string{"Kel3", "", "Жора", "Twelveletters"} {
		_, err := ParsePathName(raw)
		assert.Errorf(t, err, "name %q must be rejected", raw)
	}
	name, err := ParsePathName("keles")
	require.NoError(t, err)
	assert.Equal(t, "keles", name, "the case is kept as typed")
}
