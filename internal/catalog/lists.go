package catalog

import "sort"

// Reference lists served by GET /api/v1/catalog/* (stage 6). The maps behind the
// getters are unordered, so the HTTP layer needs deterministic slices; they are
// rebuilt per call - the dictionaries hold ten entries, the cost is nothing.
//
// The lists are the playable values only. Goblin race 9, the NPC races 12..21 and
// the unused class 10 have no dictionary entry and stay out of the lists, while the
// filter ranges MinRaceID..MaxRaceID and MinClassID..MaxClassID still accept them:
// filtering by such a value answers an empty list, not an error.

// RaceEntry is one playable race: the code of characters.race, the dictionary key
// and the faction derived from the race.
type RaceEntry struct {
	Code    uint8
	Name    string
	Faction Faction
}

// Races are the ten playable races sorted by code.
func Races() []RaceEntry {
	entries := make([]RaceEntry, 0, len(races))
	for code, info := range races {
		entries = append(entries, RaceEntry{Code: code, Name: info.name, Faction: info.faction})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Code < entries[j].Code })
	return entries
}

// ClassEntry is one playable class: the code of characters.class and the key.
type ClassEntry struct {
	Code uint8
	Name string
}

// Classes are the ten playable classes sorted by code (code 10 is unused in WotLK
// and absent).
func Classes() []ClassEntry {
	entries := make([]ClassEntry, 0, len(classes))
	for code, name := range classes {
		entries = append(entries, ClassEntry{Code: code, Name: name})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Code < entries[j].Code })
	return entries
}

// GenderEntry is one gender value of characters.gender.
type GenderEntry struct {
	Code uint8
	Name string
}

// Genders are the two genders sorted by code.
func Genders() []GenderEntry {
	entries := make([]GenderEntry, 0, len(genders))
	for code, name := range genders {
		entries = append(entries, GenderEntry{Code: code, Name: name})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Code < entries[j].Code })
	return entries
}

// EquipmentSlotEntry is one worn-area slot: the code of character_inventory.slot inside
// the equipment area and the dictionary key.
type EquipmentSlotEntry struct {
	Code uint8
	Name string
}

// EquipmentSlots are the twenty worn-area slots sorted by code.
func EquipmentSlots() []EquipmentSlotEntry {
	entries := make([]EquipmentSlotEntry, 0, len(equipmentSlots))
	for code, name := range equipmentSlots {
		entries = append(entries, EquipmentSlotEntry{Code: code, Name: name})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Code < entries[j].Code })
	return entries
}

// InventoryTypeEntry is one item_template.InventoryType code and the dictionary key.
type InventoryTypeEntry struct {
	Code uint8
	Name string
}

// InventoryTypes are the twenty-nine inventory types sorted by code.
func InventoryTypes() []InventoryTypeEntry {
	entries := make([]InventoryTypeEntry, 0, len(inventoryTypes))
	for code, name := range inventoryTypes {
		entries = append(entries, InventoryTypeEntry{Code: code, Name: name})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Code < entries[j].Code })
	return entries
}
