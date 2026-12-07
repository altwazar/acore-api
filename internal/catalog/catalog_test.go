package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The numbers here are the ones recorded in discovery/endpoint/api/v1/characters/
// README.md: ten playable races (1..11 without 9), Alliance {1,3,4,7,11}, Horde
// {2,5,6,8,10}, ten classes (1..11 without 10).
func TestRacesDictionaryMatchesDiscovery(t *testing.T) {
	wantNames := map[uint8]string{
		1:  "Human",
		2:  "Orc",
		3:  "Dwarf",
		4:  "NightElf",
		5:  "Undead",
		6:  "Tauren",
		7:  "Gnome",
		8:  "Troll",
		10: "BloodElf",
		11: "Draenei",
	}
	require.Len(t, races, len(wantNames))

	alliance, horde := 0, 0
	for id, name := range wantNames {
		got, ok := RaceName(id)
		require.Truef(t, ok, "race %d must be in the dictionary", id)
		assert.Equal(t, name, got)

		faction, ok := FactionOf(id)
		require.Truef(t, ok, "race %d must have a faction", id)
		switch faction {
		case FactionAlliance:
			alliance++
			assert.Contains(t, []uint8{1, 3, 4, 7, 11}, id)
		case FactionHorde:
			horde++
			assert.Contains(t, []uint8{2, 5, 6, 8, 10}, id)
		default:
			t.Fatalf("race %d has faction %q", id, faction)
		}
	}
	assert.Equal(t, 5, alliance)
	assert.Equal(t, 5, horde)
}

// Race 9 (Goblin) is an NPC race: valid to filter by, absent from the dictionary,
// and no character carries it - so the endpoint answers an empty list, not 400.
func TestNPCRacesAreInRangeButNotInDictionary(t *testing.T) {
	for _, id := range []uint8{9, 12, 13, MaxRaceID} {
		assert.GreaterOrEqual(t, id, MinRaceID)
		assert.LessOrEqual(t, id, MaxRaceID)
		_, ok := RaceName(id)
		assert.Falsef(t, ok, "NPC race %d must not be in the dictionary", id)
	}
	for _, id := range []uint8{0, MaxRaceID + 1} {
		assert.Falsef(t, MinRaceID <= id && id <= MaxRaceID, "race %d must be out of range", id)
	}
}

func TestClassesDictionaryMatchesDiscovery(t *testing.T) {
	wantNames := map[uint8]string{
		1: "Warrior", 2: "Paladin", 3: "Hunter", 4: "Rogue", 5: "Priest",
		6: "DeathKnight", 7: "Shaman", 8: "Mage", 9: "Warlock", 11: "Druid",
	}
	require.Len(t, classes, len(wantNames))
	for id, name := range wantNames {
		got, ok := ClassName(id)
		require.Truef(t, ok, "class %d must be in the dictionary", id)
		assert.Equal(t, name, got)
	}

	// Class 10 is inside the validated range but unused: filtering is valid, empty.
	_, ok := ClassName(10)
	assert.False(t, ok)
	assert.GreaterOrEqual(t, uint8(10), MinClassID)
	assert.LessOrEqual(t, uint8(10), MaxClassID)
}

func TestGendersDictionary(t *testing.T) {
	for code, name := range map[uint8]string{GenderMale: "Male", GenderFemale: "Female"} {
		got, ok := GenderName(code)
		require.True(t, ok)
		assert.Equal(t, name, got)
	}
	_, ok := GenderName(2)
	assert.False(t, ok)
}

// The reference lists served by GET /api/v1/catalog/* must be deterministic and
// hold exactly the playable values: races 1..11 without 9, classes 1..11 without
// 10, genders 0 and 1 - sorted by code ascending.
func TestReferenceListsAreSortedPlayableValues(t *testing.T) {
	raceList := Races()
	require.Len(t, raceList, len(races))
	wantRaceCodes := []uint8{1, 2, 3, 4, 5, 6, 7, 8, 10, 11}
	for i, e := range raceList {
		assert.Equal(t, wantRaceCodes[i], e.Code)
		name, ok := RaceName(e.Code)
		require.True(t, ok)
		assert.Equal(t, name, e.Name)
		faction, ok := FactionOf(e.Code)
		require.True(t, ok)
		assert.Equal(t, faction, e.Faction)
	}

	classList := Classes()
	require.Len(t, classList, len(classes))
	wantClassCodes := []uint8{1, 2, 3, 4, 5, 6, 7, 8, 9, 11}
	for i, e := range classList {
		assert.Equal(t, wantClassCodes[i], e.Code)
		name, ok := ClassName(e.Code)
		require.True(t, ok)
		assert.Equal(t, name, e.Name)
	}

	genderList := Genders()
	assert.Equal(t, []GenderEntry{{GenderMale, "Male"}, {GenderFemale, "Female"}}, genderList)
}
