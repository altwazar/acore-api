package characters

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// The card integration tests read the seeded test database (make testdb && make seed).
// Every number here is a fixture value recorded in
// discovery/endpoint/api/v1/characters/09-verify-card-fixtures.sql, the file that checks
// the same rows with SQL, so a seed change fails here too.

// cardHandlerRouter mounts the feature the way app.go does, over the real database, so
// the route table and the problem bodies are checked too.
func cardHandlerRouter(t *testing.T) *gin.Engine {
	t.Helper()

	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	NewHandler(integrationService(t), "enUS", testLogger()).Register(r)
	return r
}

// TestIntegrationCardKeles is the full block set of the fixtures: identity, appearance,
// time and money, PvP counters, achievements, a guild the character leads, no arena,
// skills and talents. The character is a player, so there is no bot type.
func TestIntegrationCardKeles(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 2507)
	require.NoError(t, err)
	require.True(t, found)

	assert.Equal(t, int32(2507), card.ID)
	assert.Equal(t, "Keles", card.Name)
	assert.Equal(t, 31, card.Level)
	assert.Equal(t, 10, card.Race)
	assert.Equal(t, "BloodElf", *card.RaceName)
	assert.Equal(t, "Horde", *card.Faction)
	assert.Equal(t, 2, card.Class)
	assert.Equal(t, "Paladin", *card.ClassName)

	assert.Equal(t, "2026-03-26T14:28:44Z", card.CreationDate)
	assert.False(t, card.Online)
	require.NotNil(t, card.LastSeenAt, "the fixtures keep every character offline")
	assert.Greater(t, card.TimePlayedSeconds, int64(0))
	assert.Equal(t, int64(134289), card.MoneyCopper)
	assert.Equal(t, PvPCounters{HonorPoints: 815, HonorPointsToday: 393, Kills: 46, KillsToday: 17}, card.PvP)

	require.NotNil(t, card.Guild)
	assert.Equal(t, int32(21), card.Guild.ID)
	assert.Equal(t, "Restless Fools", card.Guild.Name)
	assert.Equal(t, 0, card.Guild.Rank)
	assert.Equal(t, "Guild Master", *card.Guild.RankName)
	assert.True(t, card.Guild.IsLeader)

	require.NotNil(t, card.Achievements)
	assert.Equal(t, Achievements{Count: 30, Points: 300}, *card.Achievements)

	assert.Nil(t, card.Arena, "no team and no rating: the block is absent")

	require.NotNil(t, card.Skills)
	assert.Len(t, card.Skills, 34, "34 rows of character_skills")
	for _, s := range card.Skills {
		require.NotNilf(t, s.SkillName, "skill %d of the fixtures must resolve in the dictionary", s.Skill)
		require.NotNilf(t, s.CategoryName, "skill %d must have a category", s.Skill)
	}
	// Grouped by the category code, and by skill id inside it.
	for i := 1; i < len(card.Skills); i++ {
		assert.LessOrEqual(t, *card.Skills[i-1].Category, *card.Skills[i].Category)
		if *card.Skills[i-1].Category == *card.Skills[i].Category {
			assert.Less(t, card.Skills[i-1].Skill, card.Skills[i].Skill)
		}
	}

	require.NotNil(t, card.Talents)
	// The fixtures keep one build in the real rows and synthesize a second one on this
	// character (testdata/seed/README.md), so the card shows both: 28 points in build 1
	// and 13 in build 2, spread over the same three paladin trees. The numbers are the
	// ones 09-verify-card-fixtures.sql checks.
	require.Len(t, card.Talents.Specs, 2)
	assert.Equal(t, 1, card.Talents.Specs[0].Spec)
	assert.Equal(t, int64(28), card.Talents.Specs[0].Points)
	require.Len(t, card.Talents.Specs[0].Trees, 3)
	assert.Equal(t, 0, card.Talents.Specs[0].Trees[0].Tab)
	assert.Equal(t, "Holy", *card.Talents.Specs[0].Trees[0].TreeName)
	assert.Equal(t, int64(7), card.Talents.Specs[0].Trees[0].Points)
	assert.Equal(t, 1, card.Talents.Specs[0].Trees[1].Tab)
	assert.Equal(t, "Protection", *card.Talents.Specs[0].Trees[1].TreeName)
	assert.Equal(t, int64(5), card.Talents.Specs[0].Trees[1].Points)
	assert.Equal(t, 2, card.Talents.Specs[0].Trees[2].Tab)
	assert.Equal(t, "Retribution", *card.Talents.Specs[0].Trees[2].TreeName)
	assert.Equal(t, int64(16), card.Talents.Specs[0].Trees[2].Points)

	assert.Equal(t, 2, card.Talents.Specs[1].Spec)
	assert.Equal(t, int64(13), card.Talents.Specs[1].Points)
	require.Len(t, card.Talents.Specs[1].Trees, 3)
	assert.Equal(t, int64(10), card.Talents.Specs[1].Trees[0].Points)
	assert.Equal(t, int64(2), card.Talents.Specs[1].Trees[1].Points)
	assert.Equal(t, int64(1), card.Talents.Specs[1].Trees[2].Points)

	// The fixture row is exported with talentGroupsCount 2 and activeTalentGroup 1, the
	// only such row of the fixtures (11-active-spec.sql, 6).
	assert.True(t, card.HasSecondBuild)
	require.NotNil(t, card.ActiveSpec)
	assert.Equal(t, 2, *card.ActiveSpec)

	assert.False(t, card.IsBot)
	assert.Nil(t, card.BotType, "a player account has no playerbots_account_type row")
}

// The by-name route finds the same card whatever case it is typed in.
func TestIntegrationCardByName(t *testing.T) {
	svc := integrationService(t)

	for _, name := range []string{"Keles", "keles", "KELES"} {
		card, found, err := svc.GetByName(t.Context(), name)
		require.NoErrorf(t, err, name)
		require.Truef(t, found, name)
		assert.Equalf(t, int32(2507), card.ID, name)
		assert.Equalf(t, "Keles", card.Name, "the response carries the name as the server spells it")
	}

	_, found, err := svc.GetByName(t.Context(), "Nosuchchar")
	require.NoError(t, err)
	assert.False(t, found, "an unknown name is a miss, not an error")
}

// 2501 Auction is the empty card: level 1, no guild, no achievements, no arena, no
// talents, and yet a normal answer with the skills a fresh character is created with.
// Its account AHBOT is an auction-house bot but not a rndbot% account, so the bot rule
// of the API answers false and the LEFT JOIN on playerbots_account_type gives no type
// (09-verify-card-fixtures.sql, 4).
func TestIntegrationCardEmptyCharacter(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 2501)
	require.NoError(t, err)
	require.True(t, found)

	assert.Equal(t, 1, card.Level)
	assert.Nil(t, card.Guild, "the LEFT JOIN miss of the base query means no guild block")
	assert.Nil(t, card.Achievements, "no character_achievement rows: the COUNT(*) 0 row is not a block")
	assert.Nil(t, card.Arena)
	assert.Nil(t, card.Talents)
	require.NotNil(t, card.Skills)
	assert.Len(t, card.Skills, 14, "a level 1 character still holds the weapon and language lines")

	assert.False(t, card.IsBot, "the account AHBOT is not a rndbot% account")
	assert.Nil(t, card.BotType)

	// The JSON contract of the empty blocks: absent, not null. lastSeenAt is the one
	// nullable field the contract does write, so it stays present; the fixtures keep
	// every character with a recorded logout (09-verify-card-fixtures.sql, 6), so the
	// null of logout_time 0 is a unit-test case only.
	w := getRoute(cardHandlerRouter(t), "/api/v1/characters/2501")
	require.Equal(t, http.StatusOK, w.Code)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["data"], &raw))
	for _, key := range []string{"guild", "achievements", "arena", "talents", "botType"} {
		assert.NotContainsf(t, raw, key, "%s must be absent for a character without that data", key)
	}
	assert.Contains(t, raw, "skills")
	assert.Contains(t, raw, "hasSecondBuild", "the talent group columns of characters exist for every row")
	assert.NotContains(t, raw, "activeSpec", "one talent group says nothing about an active one")
	require.Contains(t, raw, "lastSeenAt")
	assert.IsTypef(t, "", raw["lastSeenAt"], "the fixtures record a logout for every character: %v", raw["lastSeenAt"])
}

// 506 Amaneia is the second bot type: created by the AddClass command, a level 55 death
// knight without a guild and without a single learned talent.
func TestIntegrationCardAddClassBot(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByName(t.Context(), "Amaneia")
	require.NoError(t, err)
	require.True(t, found)

	assert.Equal(t, int32(506), card.ID)
	assert.Equal(t, 55, card.Level)
	assert.Equal(t, 5, card.Race)
	assert.Equal(t, "Undead", *card.RaceName)
	assert.Equal(t, 6, card.Class)
	assert.Equal(t, "DeathKnight", *card.ClassName)
	assert.True(t, card.IsBot)
	require.NotNil(t, card.BotType)
	assert.Equal(t, 2, *card.BotType)
	assert.Equal(t, "AddClass", *card.BotTypeName)

	assert.Nil(t, card.Guild)
	assert.Nil(t, card.Talents)
	require.NotNil(t, card.Achievements)
	assert.Equal(t, Achievements{Count: 8, Points: 80}, *card.Achievements)
	assert.Len(t, card.Skills, 22)
	assert.Equal(t, int64(2000), card.MoneyCopper)
	assert.Equal(t, PvPCounters{}, card.PvP, "the counters are zero, and the block is still there")
}

// 15 Ylivoris is the other half of the same fact: achievements without talents.
func TestIntegrationCardAchievementsWithoutTalents(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 15)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Achievements)
	assert.Equal(t, Achievements{Count: 8, Points: 80}, *card.Achievements)
	assert.Nil(t, card.Talents)
}

// 346 Zanlatha is the arena shape of the fixtures: three teams, one per bracket, and a
// rating row for each of them.
func TestIntegrationCardThreeTeams(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 346)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Arena)

	require.Len(t, card.Arena.Teams, 3)
	assert.Equal(t, []int32{35, 11, 49}, []int32{card.Arena.Teams[0].ID, card.Arena.Teams[1].ID, card.Arena.Teams[2].ID})
	assert.Equal(t, []string{"2v2", "3v3", "5v5"}, []string{
		*card.Arena.Teams[0].Bracket, *card.Arena.Teams[1].Bracket, *card.Arena.Teams[2].Bracket,
	})
	assert.Equal(t, []bool{true, false, true}, []bool{
		card.Arena.Teams[0].IsCaptain, card.Arena.Teams[1].IsCaptain, card.Arena.Teams[2].IsCaptain,
	})
	assert.Equal(t, "Azeroth Athletes", card.Arena.Teams[0].Name)

	require.Len(t, card.Arena.Brackets, 3)
	assert.Equal(t, []int{0, 1, 2}, []int{
		card.Arena.Brackets[0].Slot, card.Arena.Brackets[1].Slot, card.Arena.Brackets[2].Slot,
	})
	assert.Equal(t, []string{"2v2", "3v3", "5v5"}, []string{
		*card.Arena.Brackets[0].Bracket, *card.Arena.Brackets[1].Bracket, *card.Arena.Brackets[2].Bracket,
	})
	assert.Equal(t, 1614, card.Arena.Brackets[0].Mmr)
	assert.Equal(t, 1614, card.Arena.Brackets[0].MaxMmr)
	assert.Equal(t, 1276, card.Arena.Brackets[1].Mmr)
	assert.Equal(t, 1500, card.Arena.Brackets[1].MaxMmr)
	assert.Equal(t, 1976, card.Arena.Brackets[2].Mmr)

	// The same character is the single build case of the talents block: one entry for the
	// TAB_1 bit, and the Blood tree is absent because he spent no points there.
	require.NotNil(t, card.Talents)
	require.Len(t, card.Talents.Specs, 1)
	assert.Equal(t, 1, card.Talents.Specs[0].Spec)
	assert.Equal(t, int64(71), card.Talents.Specs[0].Points)
	require.Len(t, card.Talents.Specs[0].Trees, 2)
	assert.Equal(t, 1, card.Talents.Specs[0].Trees[0].Tab)
	assert.Equal(t, "Frost", *card.Talents.Specs[0].Trees[0].TreeName)
	assert.Equal(t, int64(53), card.Talents.Specs[0].Trees[0].Points)
	assert.Equal(t, 2, card.Talents.Specs[0].Trees[1].Tab)
	assert.Equal(t, "Unholy", *card.Talents.Specs[0].Trees[1].TreeName)
	assert.Equal(t, int64(18), card.Talents.Specs[0].Trees[1].Points)

	// His row carries one talent group, so hasSecondBuild is false and activeSpec is
	// absent - the state of all 2507 characters of the roster and of 57 of 58 fixtures.
	assert.False(t, card.HasSecondBuild)
	assert.Nil(t, card.ActiveSpec)
}

// 112 Idonleron has ratings in two brackets and one team, and the team's bracket is one
// of the rated ones: the personal rating of the membership equals the MMR of that slot,
// which is how 08-dictionaries.sql proved that 5v5 is slot 2 and not type - 2.
func TestIntegrationCardOneTeamTwoRatings(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 112)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Arena)

	require.Len(t, card.Arena.Teams, 1)
	team := card.Arena.Teams[0]
	assert.Equal(t, int32(140), team.ID)
	assert.Equal(t, "A Team", team.Name)
	assert.Equal(t, 5, team.Type)
	assert.Equal(t, "5v5", *team.Bracket)
	assert.False(t, team.IsCaptain)

	require.Len(t, card.Arena.Brackets, 2)
	assert.Equal(t, "3v3", *card.Arena.Brackets[0].Bracket)
	assert.Equal(t, 1684, card.Arena.Brackets[0].Mmr)
	assert.Equal(t, "5v5", *card.Arena.Brackets[1].Bracket)
	assert.Equal(t, 1218, card.Arena.Brackets[1].Mmr)
	assert.Equal(t, 1500, card.Arena.Brackets[1].MaxMmr)

	// The team rating and the bracket rating of the same bracket agree.
	assert.Equal(t, team.Rating, card.Arena.Brackets[1].Mmr)
}

// 9 Merinna is the disband shape: a rating row with no membership anywhere.
func TestIntegrationCardRatingWithoutTeam(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 9)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Arena)
	assert.Nil(t, card.Arena.Teams)
	require.Len(t, card.Arena.Brackets, 1)
	assert.Equal(t, 0, card.Arena.Brackets[0].Slot)
	assert.Equal(t, "2v2", *card.Arena.Brackets[0].Bracket)
	assert.Equal(t, 1082, card.Arena.Brackets[0].Mmr)
	assert.Equal(t, 1500, card.Arena.Brackets[0].MaxMmr)
}

// 2 Tatasia is a plain member of a guild: rank 2, the label of that rank read from
// guild_rank, and the leader flag off.
func TestIntegrationCardGuildMember(t *testing.T) {
	svc := integrationService(t)

	card, found, err := svc.GetByID(t.Context(), 2)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, card.Guild)
	assert.Equal(t, int32(4), card.Guild.ID)
	assert.Equal(t, 2, card.Guild.Rank)
	assert.Equal(t, "Veteran", *card.Guild.RankName)
	assert.False(t, card.Guild.IsLeader)
	assert.NotEmpty(t, card.Guild.Name)
}

// The routes themselves: a card answers the envelope without meta, an unknown character
// answers the problem body, and a malformed path is rejected before the database is
// asked anything.
func TestIntegrationCardRoutes(t *testing.T) {
	r := cardHandlerRouter(t)

	w := getRoute(r, "/api/v1/characters/2507")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	body := decodeBody(t, w)
	require.Contains(t, body, "data")
	require.NotContains(t, body, "meta", "a single object is not a list")

	w = getRoute(r, "/api/v1/characters/by-name/keles")
	require.Equal(t, http.StatusOK, w.Code)
	var byName Detail
	require.NoError(t, json.Unmarshal(decodeBody(t, w)["data"], &byName))
	assert.Equal(t, int32(2507), byName.ID)

	w = getRoute(r, "/api/v1/characters/999999")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Contains(t, problem.Detail, "999999")

	w = getRoute(r, "/api/v1/characters/by-name/Nosuchchar")
	require.Equal(t, http.StatusNotFound, w.Code)

	w = getRoute(r, "/api/v1/characters/by-name/Keles12")
	require.Equal(t, http.StatusBadRequest, w.Code)

	w = getRoute(r, "/api/v1/characters/notanid")
	require.Equal(t, http.StatusBadRequest, w.Code)
}
