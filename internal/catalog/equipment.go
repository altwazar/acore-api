// Equipment dictionaries: the numbering of the worn area (which slot holds which item)
// and the inventory type of an item. Both vocabularies are the engine's: the slot order
// is EQUIPMENT_SLOT_* of the core headers, the inventory types are the INVTYPE_* defines
// of the reference (aowow/includes/defines.php lines 961-989). The measurements that
// confirm the numbering against this server's data are in
// discovery/endpoint/api/v1/equipment/04-dictionaries.sql sections 1-2.
//
// Slot names and inventory type names are different vocabularies: slot 14 is Back, while
// the cloak standing in it has inventory type 16 (INVTYPE_CLOAK). The catalog endpoints
// expose both dictionaries, keyed by their own codes.
package catalog

// EquipmentSlotName returns the key of a worn-area slot, character_inventory.slot while
// bag = 0 and slot <= 19 (the three other bag slots at 20..22 and the bank beyond 72 are
// outside the endpoint's scope, and outside this dictionary).
func EquipmentSlotName(slot uint8) (string, bool) {
	name, ok := equipmentSlots[slot]
	return name, ok
}

// equipmentSlots is EQUIPMENT_SLOT_END + 1 entries; FINGER/TRINKET are paired slots and
// BAG1 is the first of the four bag slots (20..22 exist in the data but are not gear
// positions, so they stop here).
var equipmentSlots = map[uint8]string{
	0:  "Head",
	1:  "Neck",
	2:  "Shoulder",
	3:  "Body",
	4:  "Chest",
	5:  "Waist",
	6:  "Legs",
	7:  "Feet",
	8:  "Wrist",
	9:  "Hands",
	10: "Finger1",
	11: "Finger2",
	12: "Trinket1",
	13: "Trinket2",
	14: "Back",
	15: "MainHand",
	16: "OffHand",
	17: "Ranged",
	18: "Tabard",
	19: "Bag1",
}

// InventoryTypeName returns the key of an item_template.InventoryType code.
func InventoryTypeName(invType uint8) (string, bool) {
	name, ok := inventoryTypes[invType]
	return name, ok
}

// inventoryTypes is INVTYPE_* verbatim, 0..28. 24 (Ammo) and 27 (Quiver) have no templates
// on this server but are valid codes of the engine, so the dictionary keeps them
// (discovery/endpoint/api/v1/equipment/04-dictionaries.sql section 2).
var inventoryTypes = map[uint8]string{
	0:  "NonEquip",
	1:  "Head",
	2:  "Neck",
	3:  "Shoulders",
	4:  "Body",
	5:  "Chest",
	6:  "Waist",
	7:  "Legs",
	8:  "Feet",
	9:  "Wrists",
	10: "Hands",
	11: "Finger",
	12: "Trinket",
	13: "Weapon",
	14: "Shield",
	15: "Ranged",
	16: "Cloak",
	17: "TwoHandedWeapon",
	18: "Bag",
	19: "Tabard",
	20: "Robe",
	21: "WeaponMainhand",
	22: "WeaponOffhand",
	23: "Holdable",
	24: "Ammo",
	25: "Thrown",
	26: "RangedRight",
	27: "Quiver",
	28: "Relic",
}
