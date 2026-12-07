package catalog

// Skill lines: the names and categories of character_skills.skill (the ids of the
// 150-row aowow reference aowow_skillline, rebuilt from the research database as
// recorded in discovery/endpoint/api/v1/characters/08-dictionaries.sql, 3). The
// reference texts carry no localized variant (name_loc8 is empty in every row), so
// ?locale= does not change the card. aowow_skillline is used over its DBC twin
// dbc_skillline: the two disagree on two category assignments and one name out of
// 150, and aowow_skillline is the table the server's aowow module reads.
//
// The category ids are the reference's categoryId; the labels are ours - no table
// spells them out. They group the 150 lines exactly along those ids:
// 6 weapons, 7 class, 8 armor, 9 secondary, 10 languages, 11 professions, 12 generic.
// The same file lists what falls into each (08-dictionaries.sql, 3).

type skillline struct {
	category uint8
	name     string
}

// skilllines is keyed by character_skills.skill. Every skill the roster and the
// fixtures carry resolves here (93 distinct ids, 0 unresolved); an id the reference
// does not know keeps its code and loses the name fields, the dto.go rule.
var skilllines = map[uint16]skillline{
	6:   {7, "Frost"},
	8:   {7, "Fire"},
	26:  {7, "Arms"},
	38:  {7, "Combat"},
	39:  {7, "Subtlety"},
	43:  {6, "Swords"},
	44:  {6, "Axes"},
	45:  {6, "Bows"},
	46:  {6, "Guns"},
	50:  {7, "Beast Mastery"},
	51:  {7, "Survival"},
	54:  {6, "Maces"},
	55:  {6, "Two-Handed Swords"},
	56:  {7, "Holy"},
	78:  {7, "Shadow Magic"},
	95:  {6, "Defense"},
	98:  {10, "Language: Common"},
	101: {9, "Dwarven Racial"},
	109: {10, "Language: Orcish"},
	111: {10, "Language: Dwarven"},
	113: {10, "Language: Darnassian"},
	115: {10, "Language: Taurahe"},
	118: {6, "Dual Wield"},
	124: {9, "Tauren Racial"},
	125: {9, "Orc Racial"},
	126: {9, "Night Elf Racial"},
	129: {9, "First Aid"},
	134: {7, "Feral Combat"},
	136: {6, "Staves"},
	137: {10, "Language: Thalassian"},
	138: {10, "Language: Draconic"},
	139: {10, "Language: Demon Tongue"},
	140: {10, "Language: Titan"},
	141: {10, "Language: Old Tongue"},
	142: {9, "Survival"},
	148: {9, "Horse Riding"},
	149: {9, "Wolf Riding"},
	150: {9, "Tiger Riding"},
	152: {9, "Ram Riding"},
	155: {9, "Swimming"},
	160: {6, "Two-Handed Maces"},
	162: {6, "Unarmed"},
	163: {7, "Marksmanship"},
	164: {11, "Blacksmithing"},
	165: {11, "Leatherworking"},
	171: {11, "Alchemy"},
	172: {6, "Two-Handed Axes"},
	173: {6, "Daggers"},
	176: {6, "Thrown"},
	182: {11, "Herbalism"},
	183: {12, "GENERIC (DND)"},
	184: {7, "Retribution"},
	185: {9, "Cooking"},
	186: {11, "Mining"},
	188: {7, "Pet - Imp"},
	189: {7, "Pet - Felhunter"},
	197: {11, "Tailoring"},
	202: {11, "Engineering"},
	203: {7, "Pet - Spider"},
	204: {7, "Pet - Voidwalker"},
	205: {7, "Pet - Succubus"},
	206: {7, "Pet - Infernal"},
	207: {7, "Pet - Doomguard"},
	208: {7, "Pet - Wolf"},
	209: {7, "Pet - Cat"},
	210: {7, "Pet - Bear"},
	211: {7, "Pet - Boar"},
	212: {7, "Pet - Crocolisk"},
	213: {7, "Pet - Carrion Bird"},
	214: {7, "Pet - Crab"},
	215: {7, "Pet - Gorilla"},
	217: {7, "Pet - Raptor"},
	218: {7, "Pet - Tallstrider"},
	220: {9, "Racial - Undead"},
	226: {6, "Crossbows"},
	228: {6, "Wands"},
	229: {6, "Polearms"},
	236: {7, "Pet - Scorpid"},
	237: {7, "Arcane"},
	251: {7, "Pet - Turtle"},
	253: {7, "Assassination"},
	256: {7, "Fury"},
	257: {7, "Protection"},
	267: {7, "Protection"},
	270: {7, "Pet - Generic Hunter"},
	293: {8, "Plate Mail"},
	313: {10, "Language: Gnomish"},
	315: {10, "Language: Troll"},
	333: {11, "Enchanting"},
	354: {7, "Demonology"},
	355: {7, "Affliction"},
	356: {9, "Fishing"},
	373: {7, "Enhancement"},
	374: {7, "Restoration"},
	375: {7, "Elemental Combat"},
	393: {11, "Skinning"},
	413: {8, "Mail"},
	414: {8, "Leather"},
	415: {8, "Cloth"},
	433: {8, "Shield"},
	473: {6, "Fist Weapons"},
	533: {9, "Raptor Riding"},
	553: {9, "Mechanostrider Piloting"},
	554: {9, "Undead Horsemanship"},
	573: {7, "Restoration"},
	574: {7, "Balance"},
	593: {7, "Destruction"},
	594: {7, "Holy"},
	613: {7, "Discipline"},
	633: {7, "Lockpicking"},
	653: {7, "Pet - Bat"},
	654: {7, "Pet - Hyena"},
	655: {7, "Pet - Bird of Prey"},
	656: {7, "Pet - Wind Serpent"},
	673: {10, "Language: Gutterspeak"},
	713: {9, "Kodo Riding"},
	733: {9, "Racial - Troll"},
	753: {9, "Racial - Gnome"},
	754: {9, "Racial - Human"},
	755: {11, "Jewelcrafting"},
	756: {9, "Blood Elf Racial"},
	758: {7, "Pet - Event - Remote Control"},
	759: {10, "Language: Draenei"},
	760: {9, "Draenei Racial"},
	761: {7, "Pet - Felguard"},
	762: {9, "Riding"},
	763: {7, "Pet - Dragonhawk"},
	764: {7, "Pet - Nether Ray"},
	765: {7, "Pet - Sporebat"},
	766: {7, "Pet - Warp Stalker"},
	767: {7, "Pet - Ravager"},
	768: {7, "Pet - Serpent"},
	769: {7, "Internal"},
	770: {7, "Blood"},
	771: {7, "Frost"},
	772: {7, "Unholy"},
	773: {11, "Inscription"},
	775: {7, "Pet - Moth"},
	776: {7, "Runeforging"},
	777: {7, "Mounts"},
	778: {7, "Companions"},
	780: {7, "Pet - Exotic Chimaera"},
	781: {7, "Pet - Exotic Devlisaur"},
	782: {7, "Pet - Ghoul"},
	783: {7, "Pet - Exotic Silithid"},
	784: {7, "Pet - Exotic Worm"},
	785: {7, "Pet - Wasp"},
	786: {7, "Pet - Exotic Rhino"},
	787: {7, "Pet - Exotic Core Hound"},
	788: {7, "Pet - Exotic Spirit Beast"},
}

// skillCategories labels the category ids of the reference.
var skillCategories = map[uint8]string{
	6:  "Weapons",
	7:  "Class",
	8:  "Armor",
	9:  "Secondary",
	10: "Languages",
	11: "Professions",
	12: "Generic",
}

// SkillName returns the reference name of a skill id.
func SkillName(skill uint16) (string, bool) {
	line, ok := skilllines[skill]
	return line.name, ok
}

// SkillCategory returns the category id a skill line belongs to.
func SkillCategory(skill uint16) (uint8, bool) {
	line, ok := skilllines[skill]
	return line.category, ok
}

// SkillCategoryName returns the label of a category id.
func SkillCategoryName(category uint8) (string, bool) {
	name, ok := skillCategories[category]
	return name, ok
}
