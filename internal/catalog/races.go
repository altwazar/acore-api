// Package catalog holds the enum dictionaries that turn the numeric codes stored in
// the database into human readable keys. The responses always carry both: the code
// from the column and the key from here (AGENTS.md), e.g. "race": 4, "raceName":
// "NightElf". The dictionaries cover the codes actual characters use; the validation
// ranges cover every game id so that a filter for a race with no characters is an
// empty list, not an error (see discovery/endpoint/api/v1/characters/README.md).
package catalog

import "sort"

// Faction names as they appear in the API. The characters table has no faction
// column: the faction follows from the race (the same split the game flag side uses).
type Faction string

const (
	FactionAlliance Faction = "Alliance"
	FactionHorde    Faction = "Horde"
)

// Race id bounds used to validate a filter: the race reference (aowow.aowow_races)
// holds ids 1..21, the playable WotLK ones are 1..11 and characters only ever carry
// ten of those (9 = Goblin and the rest are NPC races with no characters, so they are
// not in the dictionary below but filtering by them is valid and yields an empty list).
const (
	MinRaceID uint8 = 1
	MaxRaceID uint8 = 21
)

type raceInfo struct {
	name    string
	faction Faction
}

// races are the ten playable races, the ids match characters.race.
var races = map[uint8]raceInfo{
	1:  {"Human", FactionAlliance},
	2:  {"Orc", FactionHorde},
	3:  {"Dwarf", FactionAlliance},
	4:  {"NightElf", FactionAlliance},
	5:  {"Undead", FactionHorde},
	6:  {"Tauren", FactionHorde},
	7:  {"Gnome", FactionAlliance},
	8:  {"Troll", FactionHorde},
	10: {"BloodElf", FactionHorde},
	11: {"Draenei", FactionAlliance},
}

// RaceName returns the human readable key for a race code.
func RaceName(race uint8) (string, bool) {
	info, ok := races[race]
	return info.name, ok
}

// FactionOf returns the faction a race belongs to.
func FactionOf(race uint8) (Faction, bool) {
	info, ok := races[race]
	return info.faction, ok
}

// RacesByFaction lists the playable races of one faction, ascending by id. It is the same
// split FactionOf applies, gathered the other way round: the filter ?faction= is a race set
// on the SQL side (db/queries/characters/characters.sql spells the two sets out), and this is
// the set the Go side knows, so the discovery measurements and the tests compare the two.
// NPC races are not here - the dictionary does not carry them and the SQL filter excludes
// them the same way.
func RacesByFaction(faction Faction) []uint8 {
	var list []uint8
	for id, info := range races {
		if info.faction == faction {
			list = append(list, id)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
	return list
}
