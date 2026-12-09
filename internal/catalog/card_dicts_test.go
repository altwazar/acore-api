package catalog

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The brackets are the same three-way split written twice in the database, and the
// two numberings do not follow from each other: arena_team.type counts 2/3/5 while
// character_arena_stats.slot counts 0/1/2 (discovery/endpoint/api/v1/characters/
// 08-dictionaries.sql, 1). The test is what keeps the two maps from drifting apart.
func TestBracketMapsDescribeTheSameThreeBrackets(t *testing.T) {
	wantByType := map[uint8]ArenaBracket{2: Bracket2v2, 3: Bracket3v3, 5: Bracket5v5}
	wantBySlot := map[uint8]ArenaBracket{0: Bracket2v2, 1: Bracket3v3, 2: Bracket5v5}

	require.Len(t, bracketsByTeamType, len(wantByType))
	require.Len(t, bracketsByStatsSlot, len(wantBySlot))

	for code, bracket := range wantByType {
		got, ok := BracketForTeamType(code)
		require.Truef(t, ok, "team type %d must have a bracket", code)
		assert.Equal(t, bracket, got)
	}
	for code, bracket := range wantBySlot {
		got, ok := BracketForStatsSlot(code)
		require.Truef(t, ok, "stats slot %d must have a bracket", code)
		assert.Equal(t, bracket, got)
	}

	// 5v5 is slot 2, not slot 3: the arithmetic team type - 2 would say otherwise.
	five, ok := BracketForTeamType(5)
	require.True(t, ok)
	slot, ok := BracketForStatsSlot(2)
	require.True(t, ok)
	assert.Equal(t, five, slot)
	_, ok = BracketForStatsSlot(3)
	assert.False(t, ok, "there is no fourth bracket to fall back on")

	for _, code := range []uint8{0, 1, 4} {
		_, ok := BracketForTeamType(code)
		assert.Falsef(t, ok, "team type %d is not a bracket", code)
	}
}

// The skill line dictionary is the 150 rows of aowow.aowow_skillline; the labels of
// the seven categories are ours, so every category in the table must have one.
func TestSkilllinesCoverTheReference(t *testing.T) {
	require.Len(t, skilllines, 150)

	// The distribution over the reference categories is the fingerprint of the 150
	// rows: the same counts as aowow_skillline on the research server, and their sum
	// is the size of the table.
	wantCounts := map[uint8]int{6: 18, 7: 77, 8: 5, 9: 24, 10: 14, 11: 11, 12: 1}
	counts := map[uint8]int{}
	for _, line := range skilllines {
		counts[line.category]++
		label, ok := SkillCategoryName(line.category)
		assert.Truef(t, ok, "category %d of the reference needs a label", line.category)
		assert.NotEmpty(t, label)
		assert.NotEmpty(t, line.name)
	}
	assert.Equal(t, wantCounts, counts)

	type want struct {
		name     string
		category uint8
	}
	for id, w := range map[uint16]want{
		6:   {"Frost", 7},
		43:  {"Swords", 6},
		55:  {"Two-Handed Swords", 6},
		95:  {"Defense", 6},
		415: {"Cloth", 8},
		129: {"First Aid", 9},
		155: {"Swimming", 9},
		762: {"Riding", 9},
		98:  {"Language: Common", 10},
		109: {"Language: Orcish", 10},
		164: {"Blacksmithing", 11},
		171: {"Alchemy", 11},
		393: {"Skinning", 11},
		183: {"GENERIC (DND)", 12},
	} {
		name, ok := SkillName(id)
		require.Truef(t, ok, "skill %d must be in the dictionary", id)
		assert.Equal(t, w.name, name, "skill %d", id)
		category, ok := SkillCategory(id)
		require.Truef(t, ok, "skill %d must have a category", id)
		assert.Equal(t, w.category, category, "skill %d", id)
	}

	_, ok := SkillName(0)
	assert.False(t, ok, "skill 0 is not a line of the reference")
	_, ok = SkillName(65535)
	assert.False(t, ok)
	_, ok = SkillCategoryName(5)
	assert.False(t, ok)
}

// The talent trees are the ten classes times three tabs: the rows of
// aowow.dbc_talenttab whose classMask is not zero, the hunter pet families aside
// (08-dictionaries.sql, 2). The tab number of the reference is the tab of
// aowow_talents, counted from zero.
func TestTalentTreesCoverEveryPlayableClass(t *testing.T) {
	require.Len(t, talentTrees, 30)

	firstTab := map[uint8]string{
		1: "Arms", 2: "Holy", 3: "Beast Mastery", 4: "Assassination", 5: "Discipline",
		6: "Blood", 7: "Elemental", 8: "Arcane", 9: "Affliction", 11: "Balance",
	}
	for _, class := range []uint8{1, 2, 3, 4, 5, 6, 7, 8, 9, 11} {
		for tab := uint8(0); tab <= 2; tab++ {
			_, ok := TalentTreeName(class, tab)
			assert.Truef(t, ok, "class %d tab %d must have a tree name", class, tab)
		}
		name, ok := TalentTreeName(class, 0)
		require.Truef(t, ok, "class %d must have a first tree", class)
		assert.Equalf(t, firstTab[class], name, "first tree of class %d", class)
	}

	// Class 10 is unused and tab 3 does not exist; an unknown pair leaves the code
	// without a name rather than guessing one.
	_, ok := TalentTreeName(10, 0)
	assert.False(t, ok)
	_, ok = TalentTreeName(1, 3)
	assert.False(t, ok)
	_, ok = TalentTreeName(3, 2)
	assert.True(t, ok, "Survival is the third tree of the hunter")
}

// The tree art stem is derived from the class dictionary, not stored: the 30 trees
// of the dictionary must all build the <class file>_<tab + 1> stem the static tree
// of the web front carries (discovery/endpoint/api/v1/talents/03-tree-art.sql).
func TestTalentTreeImageStems(t *testing.T) {
	want := map[uint8]string{
		1: "warrior", 2: "paladin", 3: "hunter", 4: "rogue", 5: "priest",
		6: "deathknight", 7: "shaman", 8: "mage", 9: "warlock", 11: "druid",
	}
	for class, file := range want {
		for tab := uint8(0); tab <= 2; tab++ {
			image, ok := TalentTreeImage(class, tab)
			require.Truef(t, ok, "class %d must have an art stem", class)
			assert.Equalf(t, file+"_"+strconv.Itoa(int(tab)+1), image, "tree %d of class %d", tab, class)
		}
	}

	// The same gaps as the name dictionary: no class 10, no tab 3.
	_, ok := TalentTreeImage(10, 0)
	assert.False(t, ok)
	_, ok = TalentTreeImage(2, 3)
	assert.False(t, ok)
}

// The bot type labels come from the column comment of playerbots_account_type: the
// numbers are in the database, the words are not (08-dictionaries.sql, 4).
func TestBotTypeLabels(t *testing.T) {
	for code, name := range map[uint8]string{0: "Unassigned", 1: "RNDbot", 2: "AddClass"} {
		got, ok := BotTypeName(code)
		require.Truef(t, ok, "account type %d must have a label", code)
		assert.Equal(t, name, got)
	}
	_, ok := BotTypeName(3)
	assert.False(t, ok)
}
