// Item dictionaries: the coded vocabularies an item row carries - quality, socket
// color mask, damage type, stat type, and the class/subclass pair. The keys are the
// engine constants of the reference (aowow/includes/defines.php: ITEM_QUALITY_* at
// 999-1006, ITEM_MOD_* at 446-489, ITEM_CLASS_*/ITEM_SUBCLASS_* at 1009-1124); the
// measurements that keep the dictionaries honest against this server's data are in
// discovery/endpoint/api/v1/equipment/03-stats.sql.
//
// Only Quality, InventoryType and the class/subclass pair appear as columns of
// item_template; socket colors, damage types and stat types are the interpretation of
// the mask and id columns, so the values of those dictionaries never reach the API for
// codes the data does not carry.
package catalog

// QualityName returns the key of an item_template.Quality code (ITEM_QUALITY_*). The
// labels are the tooltip names the client shows; the data covers 0..7
// (discovery/endpoint/api/v1/equipment/03-stats.sql section 4).
func QualityName(quality uint8) (string, bool) {
	name, ok := qualities[quality]
	return name, ok
}

var qualities = map[uint8]string{
	0: "Junk",
	1: "Common",
	2: "Uncommon",
	3: "Rare",
	4: "Epic",
	5: "Legendary",
	6: "Artifact",
	7: "Heirloom",
}

// SocketColorName returns the key of a socketColor_i mask. The column is a bit mask of
// the four gem colors (1 << colorId), and the full Red|Yellow|Blue mask is what the
// client prints as a Prismatic socket - five values occur in the data and nothing else
// (discovery/endpoint/api/v1/equipment/03-stats.sql section 5).
func SocketColorName(mask uint8) (string, bool) {
	name, ok := socketColors[mask]
	return name, ok
}

var socketColors = map[uint8]string{
	1:  "Meta",
	2:  "Red",
	4:  "Yellow",
	8:  "Blue",
	14: "Prismatic",
}

// DamageTypeName returns the key of a dmg_type_i code (SPELL_SCHOOL_*); all seven
// schools appear on this server's weapons (03-stats.sql section 2).
func DamageTypeName(school uint8) (string, bool) {
	name, ok := damageTypes[school]
	return name, ok
}

var damageTypes = map[uint8]string{
	0: "Physical",
	1: "Holy",
	2: "Fire",
	3: "Nature",
	4: "Frost",
	5: "Shadow",
	6: "Arcane",
}

// StatTypeName returns the key of a stat_type_i code (ITEM_MOD_*). The dictionary holds
// every id the engine defines, 0..48; the holes (2, 8..11) were never defined and the
// Cataclysm mods above 48 are commented out in the reference, so no real column value
// is outside this map. stat_type 0 marks an empty pair - the endpoint never answers it,
// the entry is here only so the dictionary mirrors the enum.
func StatTypeName(mod uint8) (string, bool) {
	name, ok := statTypes[mod]
	return name, ok
}

var statTypes = map[uint8]string{
	0:  "Mana",
	1:  "Health",
	3:  "Agility",
	4:  "Strength",
	5:  "Intellect",
	6:  "Spirit",
	7:  "Stamina",
	12: "DefenseSkillRating",
	13: "DodgeRating",
	14: "ParryRating",
	15: "BlockRating",
	16: "HitMeleeRating",
	17: "HitRangedRating",
	18: "HitSpellRating",
	19: "CritMeleeRating",
	20: "CritRangedRating",
	21: "CritSpellRating",
	22: "HitTakenMeleeRating",
	23: "HitTakenRangedRating",
	24: "HitTakenSpellRating",
	25: "CritTakenMeleeRating",
	26: "CritTakenRangedRating",
	27: "CritTakenSpellRating",
	28: "HasteMeleeRating",
	29: "HasteRangedRating",
	30: "HasteSpellRating",
	31: "HitRating",
	32: "CritRating",
	33: "HitTakenRating",
	34: "CritTakenRating",
	35: "ResilienceRating",
	36: "HasteRating",
	37: "ExpertiseRating",
	38: "AttackPower",
	39: "RangedAttackPower",
	40: "FeralAttackPower",
	41: "SpellHealingDone",
	42: "SpellDamageDone",
	43: "ManaRegeneration",
	44: "ArmorPenetrationRating",
	45: "SpellPower",
	46: "HealthRegen",
	47: "SpellPenetration",
	48: "BlockValue",
}

// ItemClassName returns the key of an item_template.class code (ITEM_CLASS_*). This
// build of acore_world has no item_class/item_subclass tables, so the names are static
// reference constants (discovery/endpoint/api/v1/equipment/03-stats.sql section 6).
func ItemClassName(itemClass uint8) (string, bool) {
	name, ok := itemClasses[itemClass]
	return name, ok
}

var itemClasses = map[uint8]string{
	0:  "Consumable",
	1:  "Container",
	2:  "Weapon",
	3:  "Gem",
	4:  "Armor",
	5:  "Reagent",
	6:  "Projectile",
	7:  "TradeGoods",
	8:  "Generic",
	9:  "Recipe",
	10: "Money",
	11: "Quiver",
	12: "Quest",
	13: "Key",
	14: "Permanent",
	15: "Miscellaneous",
	16: "Glyph",
}

// ItemSubclassName returns the key of an item_template.subclass code. Subclass numbers
// are only meaningful inside a class, so the lookup is the pair. The maps are the
// ITEM_SUBCLASS_* blocks of the reference (defines.php 1027-1095); the quiver pair is
// the core's own numbering (2 = arrows, 3 = bullets), which the reference file does not
// list. A pair the dictionary does not know has no name and the response omits it.
func ItemSubclassName(itemClass, subclass uint8) (string, bool) {
	bySub, ok := itemSubclasses[itemClass]
	if !ok {
		return "", false
	}
	name, ok := bySub[subclass]
	return name, ok
}

var itemSubclasses = map[uint8]map[uint8]string{
	// Consumable.
	0: {
		0: "Consumable", 1: "Potion", 2: "Elixir", 3: "Flask", 4: "Scroll",
		5: "Food", 6: "ItemEnhancement", 7: "Bandage", 8: "MiscConsumable",
	},
	// Container.
	1: {
		0: "Bag", 1: "SoulBag", 2: "HerbBag", 3: "EnchantingBag", 4: "EngineeringBag",
		5: "GemBag", 6: "MiningBag", 7: "LeatherworkingBag", 8: "InscriptionBag",
	},
	// Weapon. 9 is the obsolete slot pair and 20 the fishing pole.
	2: {
		0: "OneHandAxe", 1: "TwoHandAxe", 2: "Bow", 3: "Gun", 4: "OneHandMace",
		5: "TwoHandMace", 6: "Polearm", 7: "OneHandSword", 8: "TwoHandSword",
		9: "Obsolete", 10: "Staff", 11: "OneHandExotic", 12: "TwoHandExotic",
		13: "FistWeapon", 14: "MiscWeapon", 15: "Dagger", 16: "Thrown", 17: "Spear",
		18: "Crossbow", 19: "Wand", 20: "FishingPole",
	},
	// Gem.
	3: {
		0: "RedGem", 1: "BlueGem", 2: "YellowGem", 3: "PurpleGem", 4: "GreenGem",
		5: "OrangeGem", 6: "MetaGem", 7: "SimpleGem", 8: "PrismaticGem",
	},
	// Armor. 5 (Buckler) is obsolete and unused on this server.
	4: {
		0: "MiscArmor", 1: "ClothArmor", 2: "LeatherArmor", 3: "MailArmor",
		4: "PlateArmor", 5: "Buckler", 6: "Shield", 7: "Libram", 8: "Idol",
		9: "Totem", 10: "Sigil",
	},
	// Quiver: the core's ITEM_SUBCLASS_ARROW/BULLET pair.
	11: {2: "Arrow", 3: "Bullet"},
	// Quest items carry a single subclass.
	12: {0: "Quest"},
}
