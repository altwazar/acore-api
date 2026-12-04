package catalog

// Class id bounds used to validate a filter: characters.class carries ids 1..11,
// id 10 is unused in WotLK so it is valid to filter by but no character has it.
const (
	MinClassID uint8 = 1
	MaxClassID uint8 = 11
)

// classes are the ten playable classes, the ids match characters.class. The
// DeathKnight is 6: added in WotLK, and the server has them.
var classes = map[uint8]string{
	1:  "Warrior",
	2:  "Paladin",
	3:  "Hunter",
	4:  "Rogue",
	5:  "Priest",
	6:  "DeathKnight",
	7:  "Shaman",
	8:  "Mage",
	9:  "Warlock",
	11: "Druid",
}

// ClassName returns the human readable key for a class code.
func ClassName(class uint8) (string, bool) {
	name, ok := classes[class]
	return name, ok
}
