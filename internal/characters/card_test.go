package characters

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The pointers of CardBase are the LEFT JOIN misses of the base query, and the tests
// below hand them out by hand.
func pU8(v uint8) *uint8    { return &v }
func pI32(v int32) *int32   { return &v }
func pStr(v string) *string { return &v }

// richCardBase is the fixture character Keles, guid 2507 of testdata/seed: a level 31
// Blood Elf paladin, the guild master of guild 21 "Restless Fools", with achievements,
// arena ratings in three brackets and talents in three trees of two builds. The numbers
// are the ones 09-verify-card-fixtures.sql checks against the seeded test database, so the
// unit assembly and the integration answer describe the same card.
func richCardBase() CardBase {
	return CardBase{
		ID: 2507, Name: "Keles", Level: 31, Gender: 1, Race: 10, Class: 2,
		Skin: 0, Face: 5, HairStyle: 20, HairColor: 2, FacialStyle: 0,
		CreationEpoch: 1774535324, Online: false, LogoutTime: 1774600000,
		TimePlayed: 12345, LevelTime: 6789, Money: 134289,
		TotalHonorPoints: 815, TodayHonorPoints: 393, TotalKills: 46, TodayKills: 17,
		TalentGroupsCount: 2, ActiveTalentGroup: 1,
		IsBot:         false,
		GuildID:       pI32(21),
		GuildName:     pStr("Restless Fools"),
		GuildRank:     pU8(0),
		GuildRankName: pStr("Guild Master"),
		GuildIsLeader: true,
	}
}

// richFake is the same fixture character as the blocks the seven card queries answer.
func richFake() *fakeRepository {
	return &fakeRepository{
		card:   richCardBase(),
		cardOK: true,
		teams: []ArenaTeamRow{
			{ID: 35, Name: "Test Five", Type: 2, Rating: 1614, IsCaptain: true},
			{ID: 11, Name: "Test Three", Type: 3, Rating: 1276},
			{ID: 49, Name: "Test Team", Type: 5, Rating: 1976, IsCaptain: true},
		},
		brackets: []ArenaBracketRow{
			{Slot: 0, Mmr: 1614, MaxMmr: 1802},
			{Slot: 1, Mmr: 1276, MaxMmr: 1276},
			{Slot: 2, Mmr: 1976, MaxMmr: 2050},
		},
		ach: AchievementsRow{Count: 30, Points: 300},
		// The rows arrive in skill order, as the query orders them; the assembly
		// regroups them by category.
		skillRows: []SkillRow{
			{Skill: 43, Value: 200, Max: 200},
			{Skill: 95, Value: 1, Max: 1},
			{Skill: 98, Value: 1, Max: 1},
			{Skill: 129, Value: 5, Max: 5},
			{Skill: 164, Value: 40, Max: 40},
			{Skill: 183, Value: 1, Max: 1},
			{Skill: 9999, Value: 1, Max: 1},
		},
		talentRows: []TalentPointRow{
			{Tab: pU8(0), Spec1: 7, Spec2: 10},
			{Tab: pU8(1), Spec1: 5, Spec2: 2},
			{Tab: pU8(2), Spec1: 16, Spec2: 1},
			{}, // the reference miss bucket: no tree, no rank, so no points either
		},
	}
}

func TestGetByIDAssemblesTheCard(t *testing.T) {
	repo := richFake()

	card, found, err := NewService(repo).GetByID(context.Background(), 2507)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card)

	assert.Equal(t, int32(2507), card.ID)
	assert.Equal(t, "Keles", card.Name)
	assert.Equal(t, 31, card.Level)
	assert.Equal(t, 10, card.Race)
	require.NotNil(t, card.RaceName)
	assert.Equal(t, "BloodElf", *card.RaceName)
	require.NotNil(t, card.Faction)
	assert.Equal(t, "Horde", *card.Faction)
	require.NotNil(t, card.ClassName)
	assert.Equal(t, "Paladin", *card.ClassName)
	require.NotNil(t, card.GenderName)
	assert.Equal(t, "Female", *card.GenderName)

	// creation_date arrives as an epoch and leaves as RFC3339 in UTC, whatever the
	// session time zone of the server that answered.
	assert.Equal(t, "2026-03-26T14:28:44Z", card.CreationDate)
	assert.False(t, card.Online)
	require.NotNil(t, card.LastSeenAt)
	assert.Equal(t, "2026-03-27T08:26:40Z", *card.LastSeenAt)
	assert.Equal(t, int64(12345), card.TimePlayedSeconds)
	assert.Equal(t, int64(6789), card.LevelTimeSeconds)
	assert.Equal(t, int64(134289), card.MoneyCopper)
	assert.Equal(t, PvPCounters{HonorPoints: 815, HonorPointsToday: 393, Kills: 46, KillsToday: 17}, card.PvP)

	require.NotNil(t, card.Guild)
	assert.Equal(t, GuildCard{ID: 21, Name: "Restless Fools", Rank: 0, RankName: pStr("Guild Master"), IsLeader: true}, *card.Guild)

	require.NotNil(t, card.Achievements)
	assert.Equal(t, Achievements{Count: 30, Points: 300}, *card.Achievements)

	require.NotNil(t, card.Arena)
	require.Len(t, card.Arena.Teams, 3)
	assert.Equal(t, "2v2", *card.Arena.Teams[0].Bracket)
	assert.True(t, card.Arena.Teams[0].IsCaptain)
	assert.Equal(t, "3v3", *card.Arena.Teams[1].Bracket)
	assert.False(t, card.Arena.Teams[1].IsCaptain)
	assert.Equal(t, 5, card.Arena.Teams[2].Type)
	assert.Equal(t, "5v5", *card.Arena.Teams[2].Bracket)
	require.Len(t, card.Arena.Brackets, 3)
	assert.Equal(t, []string{"2v2", "3v3", "5v5"}, []string{
		string(*card.Arena.Brackets[0].Bracket),
		string(*card.Arena.Brackets[1].Bracket),
		string(*card.Arena.Brackets[2].Bracket),
	}, "the stats slot names the same bracket the team of that rating plays in")
	assert.Equal(t, 1976, card.Arena.Brackets[2].Mmr)
	assert.Equal(t, 2050, card.Arena.Brackets[2].MaxMmr)

	// Grouped by category, ascending by its code; the id the reference does not know is
	// last and keeps no labels.
	require.Len(t, card.Skills, 7)
	assert.Equal(t, []int{43, 95, 129, 98, 164, 183, 9999}, []int{
		card.Skills[0].Skill, card.Skills[1].Skill, card.Skills[2].Skill, card.Skills[3].Skill,
		card.Skills[4].Skill, card.Skills[5].Skill, card.Skills[6].Skill,
	})
	assert.Equal(t, "Swords", *card.Skills[0].SkillName)
	assert.Equal(t, 6, *card.Skills[0].Category)
	assert.Equal(t, "Weapons", *card.Skills[0].CategoryName)
	assert.Equal(t, "First Aid", *card.Skills[2].SkillName)
	assert.Equal(t, "Languages", *card.Skills[3].CategoryName)
	assert.Equal(t, "Blacksmithing", *card.Skills[4].SkillName)
	assert.Equal(t, "Professions", *card.Skills[4].CategoryName)
	assert.Equal(t, 9999, card.Skills[6].Skill)
	assert.Nil(t, card.Skills[6].SkillName)
	assert.Nil(t, card.Skills[6].Category)
	assert.Nil(t, card.Skills[6].CategoryName)

	require.NotNil(t, card.Talents)
	// Two builds, the trees of each in tab order, and the reference miss bucket left out.
	require.Len(t, card.Talents.Specs, 2)
	spec1, spec2 := card.Talents.Specs[0], card.Talents.Specs[1]
	assert.Equal(t, 1, spec1.Spec)
	assert.Equal(t, int64(28), spec1.Points)
	require.Len(t, spec1.Trees, 3)
	assert.Equal(t, 0, spec1.Trees[0].Tab)
	assert.Equal(t, "Holy", *spec1.Trees[0].TreeName)
	assert.Equal(t, int64(7), spec1.Trees[0].Points)
	assert.Equal(t, 1, spec1.Trees[1].Tab)
	assert.Equal(t, "Protection", *spec1.Trees[1].TreeName)
	assert.Equal(t, int64(5), spec1.Trees[1].Points)
	assert.Equal(t, 2, spec1.Trees[2].Tab)
	assert.Equal(t, "Retribution", *spec1.Trees[2].TreeName)
	assert.Equal(t, int64(16), spec1.Trees[2].Points)

	assert.Equal(t, 2, spec2.Spec)
	assert.Equal(t, int64(13), spec2.Points)
	require.Len(t, spec2.Trees, 3)
	assert.Equal(t, int64(10), spec2.Trees[0].Points)
	assert.Equal(t, int64(2), spec2.Trees[1].Points)
	assert.Equal(t, int64(1), spec2.Trees[2].Points)

	// The two talent group columns of the same row of characters: the fixture character
	// has a second build and stands in it, and 2 is the second entry of specs.
	assert.True(t, card.HasSecondBuild)
	require.NotNil(t, card.ActiveSpec)
	assert.Equal(t, 2, *card.ActiveSpec)
	assert.Equal(t, card.Talents.Specs[1].Spec, *card.ActiveSpec)

	assert.False(t, card.IsBot)
	assert.Nil(t, card.BotType, "the account has no playerbots_account_type row")
	assert.Nil(t, card.BotTypeName)
}

// A level 1 character with no guild, no achievements, no arena and no talents still has
// a card: the empty blocks are absent from the JSON, and the skills are there because
// every character holds their weapon and language lines.
func TestGetByIDOmitsAbsentBlocks(t *testing.T) {
	repo := &fakeRepository{
		card: CardBase{
			ID: 2501, Name: "Auction", Level: 1, Gender: 0, Race: 2, Class: 4,
			CreationEpoch: 1774500000, Online: true, LogoutTime: 0,
			Money: 0, IsBot: true, BotType: pU8(2),
		},
		cardOK:    true,
		skillRows: []SkillRow{{Skill: 43, Value: 1, Max: 1}},
	}

	card, found, err := NewService(repo).GetByName(context.Background(), "Auction")
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card)

	assert.Nil(t, card.Guild, "a guild-less character has no guild block")
	assert.Nil(t, card.Achievements, "no achievement rows means no block, not a zero one")
	assert.Nil(t, card.Arena, "neither a team nor a rating")
	assert.Nil(t, card.Talents, "no talent rows")
	assert.NotNil(t, card.Skills)
	assert.Len(t, card.Skills, 1)

	assert.True(t, card.Online)
	assert.Nil(t, card.LastSeenAt, "logout_time zero is the server's no recorded logout, written as null")
	assert.False(t, card.HasSecondBuild, "talentGroupsCount 1, the value every row of the roster carries")
	assert.Nil(t, card.ActiveSpec, "with one build the group the character stands in says nothing")

	require.NotNil(t, card.BotType)
	assert.Equal(t, 2, *card.BotType)
	require.NotNil(t, card.BotTypeName)
	assert.Equal(t, "AddClass", *card.BotTypeName)
	assert.True(t, card.IsBot)
}

// A character with arena ratings but no team - the disband case the fixtures keep for
// guid 9 - answers the bracket half of the block only.
func TestGetByIDRatingsWithoutTeam(t *testing.T) {
	repo := &fakeRepository{
		card:       CardBase{ID: 9, Name: "Merinna", Level: 80, Race: 4, Class: 5},
		cardOK:     true,
		brackets:   []ArenaBracketRow{{Slot: 0, Mmr: 1082, MaxMmr: 1500}},
		ach:        AchievementsRow{Count: 120, Points: 1200},
		skillRows:  []SkillRow{{Skill: 43, Value: 1, Max: 1}},
		talentRows: []TalentPointRow{{}},
	}

	card, found, err := NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Arena)
	assert.Nil(t, card.Arena.Teams, "the team half is absent on its own")
	require.Len(t, card.Arena.Brackets, 1)
	assert.Equal(t, "2v2", *card.Arena.Brackets[0].Bracket)

	// A talent row whose spell the reference does not name has no tab and, with no rank,
	// no points either, so there is nothing to report and the block is absent. Measured,
	// the roster has no such row (10-talent-points.sql, 8).
	assert.Nil(t, card.Talents)
}

// A build that spends nothing in a tree loses that tree, and a build that spends nothing
// anywhere loses itself: an empty tree or an empty build says nothing about the character.
// These are shapes of the two sums, so they are tested here rather than in the fixtures.
func TestGetByIDTalentEmptyTreeAndBuild(t *testing.T) {
	repo := &fakeRepository{
		card:       CardBase{ID: 9, Name: "Merinna", Level: 80, Race: 4, Class: 5},
		cardOK:     true,
		talentRows: []TalentPointRow{{Tab: pU8(0), Spec1: 7, Spec2: 4}, {Tab: pU8(1), Spec1: 5}},
	}

	card, found, err := NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Talents)
	require.Len(t, card.Talents.Specs, 2)
	assert.Equal(t, int64(12), card.Talents.Specs[0].Points)
	require.Len(t, card.Talents.Specs[0].Trees, 2)
	assert.Equal(t, int64(4), card.Talents.Specs[1].Points)
	require.Len(t, card.Talents.Specs[1].Trees, 1, "the tree its build spent nothing on is left out")
	assert.Equal(t, 0, card.Talents.Specs[1].Trees[0].Tab)

	// The same character with only one build's points: one entry, not an empty second one.
	repo.talentRows = []TalentPointRow{{Tab: pU8(0), Spec1: 7}}
	card, found, err = NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Talents)
	require.Len(t, card.Talents.Specs, 1, "the second bit never appears in these rows")
	assert.Equal(t, 1, card.Talents.Specs[0].Spec)
}

// The two group fields of characters are not read off the talents block, so they answer
// what the columns say even when the block and the columns disagree. Both shapes are
// measured as possible: a second group may hold no points at all, and a character with two
// groups may have learned nothing yet (11-active-spec.sql, 5).
func TestGetByIDTalentGroups(t *testing.T) {
	repo := &fakeRepository{
		card: CardBase{
			ID: 9, Name: "Merinna", Level: 80, Race: 4, Class: 5,
			TalentGroupsCount: 2, ActiveTalentGroup: 1,
		},
		cardOK:     true,
		talentRows: []TalentPointRow{{Tab: pU8(0), Spec1: 7}},
	}

	card, found, err := NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Talents)
	assert.True(t, card.HasSecondBuild)
	require.NotNil(t, card.ActiveSpec)
	assert.Equal(t, 2, *card.ActiveSpec)
	assert.Len(t, card.Talents.Specs, 1, "the empty second group is not a spec entry")

	// No talent rows at all: the block is absent, the two columns still answer, because
	// they are a fact about the character and not about its talents.
	repo.talentRows = nil
	card, found, err = NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, found)
	assert.Nil(t, card.Talents)
	assert.True(t, card.HasSecondBuild)
	require.NotNil(t, card.ActiveSpec)
	assert.Equal(t, 2, *card.ActiveSpec)

	// The active group is a state that changes during play, so the same two groups
	// answer the other index too - the field is the column plus one, not the first entry
	// of specs.
	repo.card.ActiveTalentGroup = 0
	card, _, err = NewService(repo).GetByID(context.Background(), 9)
	require.NoError(t, err)
	require.NotNil(t, card.ActiveSpec)
	assert.Equal(t, 1, *card.ActiveSpec)
}

func TestCardUnknownCharacter(t *testing.T) {
	repo := &fakeRepository{cardOK: false}

	card, found, err := NewService(repo).GetByID(context.Background(), 999999)
	require.NoError(t, err)
	assert.False(t, found, "no such guid is a miss, not an error")
	assert.Nil(t, card)

	card, found, err = NewService(repo).GetByName(context.Background(), "Nope")
	require.NoError(t, err)
	assert.False(t, found)
	assert.Nil(t, card)
	assert.Equal(t, "Nope", repo.lastName, "the name reaches the query as typed")
}

func TestCardDatabaseError(t *testing.T) {
	repo := &fakeRepository{err: errors.New("connection reset by peer")}

	_, found, err := NewService(repo).GetByID(context.Background(), 2507)
	require.Error(t, err)
	assert.False(t, found)

	_, found, err = NewService(repo).GetByName(context.Background(), "Keles")
	require.Error(t, err)
	assert.False(t, found)
}

func TestParsePathID(t *testing.T) {
	id, err := ParsePathID("2507")
	require.NoError(t, err)
	assert.Equal(t, int32(2507), id)

	for _, raw := range []string{"", "0", "-1", "abc", "2507abc", "99999999999999999999"} {
		_, err := ParsePathID(raw)
		assert.Error(t, err, "%q is not a character id", raw)
	}
}

func TestParsePathName(t *testing.T) {
	for _, raw := range []string{"K", "Keles", "keles", "KELES", "Amantheia", "IllidanStorm"} {
		name, err := ParsePathName(raw)
		require.NoError(t, err)
		assert.Equal(t, raw, name, "the case is kept, the query folds it")
	}

	// The game's own rule the pattern encodes: one to twelve Latin letters, so a digit,
	// a hyphen, a Cyrillic name or a thirteen letter one never reaches the database.
	for _, raw := range []string{"", "Keles1", "Kel-es", "Келес", "IllidanStormra", "IllidanStormragex", "%", "Keles "} {
		_, err := ParsePathName(raw)
		assert.Error(t, err, "%q is not a character name", raw)
	}
}
