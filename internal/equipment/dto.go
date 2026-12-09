// Package equipment answers GET /api/v1/characters/{id}/equipment and
// GET /api/v1/characters/by-name/{name}/equipment: what a character wears, one object
// per equipped item (stage 9, discovery/endpoint/api/v1/equipment/).
//
// "Worn" is bag = 0 AND slot <= 19 of character_inventory - the bag column is the guid
// of the container holding the item, and above slot 19 the bag = 0 rows are the other
// bag slots, the cells of the worn bags and the bank. The endpoint answers the worn
// area only: bag and bank contents and equipment presets are out of scope
// (README of the discovery directory, "Known data gaps" in openapi.yaml).
//
// Item texts come from the server itself (item_template + item_template_locale), the
// icon and the enchantment/suffix/set texts from the aowow reference - the DBC mirror
// tables of acore_world are empty on this server. Reference texts that the reference
// does not carry are omitted from the answer rather than guessed, and the localized
// reference texts (enchantment, suffix, set) exist only in enUS on this server, so
// those names are English in every locale.
package equipment

// Response is the data block of both routes: the character the equipment was read for
// and the items ordered by slot. There is no pagination - the worn area holds at most
// twenty rows - so the list is always complete.
type Response struct {
	CharacterID   int32     `json:"characterId"`
	CharacterName string    `json:"characterName"`
	Items         []ItemDTO `json:"items"`
}

// Meta is the meta block of the answer: only the echoed locale, the list has no
// pagination and a fixed ordering by slot.
type Meta struct {
	Locale string `json:"locale"`
}

// ItemDTO is one equipped item. Codes and dictionary keys go together (AGENTS.md):
// quality/qualityName, invType/invTypeName, itemClass/itemClassName +
// itemSubclass/itemSubclassName; a code the catalog dictionary does not know answers
// without its name. The fields of an item that does not have them are absent, not
// null: durability of an item that cannot wear out, delay and damages of a item that
// does not swing, containerSlots of anything but a bag, sockets, socketBonus,
// enchant, randomProperty and set of items without them.
type ItemDTO struct {
	Slot             int    `json:"slot"`
	SlotName         string `json:"slotName,omitempty"`
	ItemGuid         int32  `json:"itemGuid"`
	ItemEntry        int32  `json:"itemEntry"`
	Name             string `json:"name"`
	Icon             string `json:"icon,omitempty"`
	Quality          int    `json:"quality"`
	QualityName      string `json:"qualityName,omitempty"`
	InvType          int    `json:"invType"`
	InvTypeName      string `json:"invTypeName,omitempty"`
	ItemClass        int    `json:"itemClass"`
	ItemClassName    string `json:"itemClassName,omitempty"`
	ItemSubclass     int    `json:"itemSubclass"`
	ItemSubclassName string `json:"itemSubclassName,omitempty"`
	ItemLevel        int    `json:"itemLevel"`
	RequiredLevel    int    `json:"requiredLevel"`

	// Durability comes as a pair and only for items that can wear out
	// (MaxDurability > 0); both halves are the same instance/template numbers.
	DurabilityCurrent *int `json:"durabilityCurrent,omitempty"`
	DurabilityMax     *int `json:"durabilityMax,omitempty"`

	// Armor and block answer 0 for items without them (shields are the only items
	// with block on this server, discovery 03-stats.sql section 3).
	Armor int `json:"armor"`
	Block int `json:"block"`

	// ContainerSlots is set only for containers - a bag in slot 19 is real gear.
	ContainerSlots *int `json:"containerSlots,omitempty"`

	// Delay is the weapon speed in milliseconds and only meaningful next to
	// damages; the template default of 1000 on a non-weapon says nothing, so the
	// field appears together with the damages array and nowhere else.
	Delay   *int        `json:"delay,omitempty"`
	Damages []DamageDTO `json:"damages,omitempty"`

	// Stats are the filled stat pairs, the empty ones (type 0) are not answered.
	Stats []StatDTO `json:"stats,omitempty"`

	// Sockets lists the socket color masks of the item; what is inserted in them
	// is engine state and not exposed (Known data gaps). SocketBonus is the
	// enchantment text the socket grants, an id of the same reference as enchant.
	Sockets     []SocketDTO `json:"sockets,omitempty"`
	SocketBonus *RefDTO     `json:"socketBonus,omitempty"`

	// Enchant is the enchantment applied to the instance (first group of
	// item_instance.enchantments), RandomProperty the random suffix of the
	// instance, Set the item set of the template. The three are independent: one
	// item can carry an enchantment and a suffix at once (discovery 01-sources.sql
	// section 6); their aowow loc columns are empty on this server, so the loc0
	// text answers for every locale.
	Enchant        *RefDTO `json:"enchant,omitempty"`
	RandomProperty *RefDTO `json:"randomProperty,omitempty"`
	Set            *RefDTO `json:"set,omitempty"`
}

// DamageDTO is one damage group of a weapon. A template carries at most two groups
// (03-stats.sql section 2); type is the SPELL_SCHOOL_* code.
type DamageDTO struct {
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Type     int     `json:"type"`
	TypeName string  `json:"typeName,omitempty"`
}

// StatDTO is one filled (stat_type_i, stat_value_i) pair: an ITEM_MOD_* code and a
// signed value - items with a downside exist (-25 armor up to +2500 attack power).
type StatDTO struct {
	Type  int    `json:"type"`
	Name  string `json:"name,omitempty"`
	Value int    `json:"value"`
}

// SocketDTO is one socket of the template: the color mask as stored and its name
// (1 Meta, 2 Red, 4 Yellow, 8 Blue, 14 Prismatic).
type SocketDTO struct {
	Color     int    `json:"color"`
	ColorName string `json:"colorName,omitempty"`
}

// RefDTO is a reference object answered by id and text: enchantment, suffix, set or
// socket bonus. An id the reference does not know is still answered, without a name.
type RefDTO struct {
	ID   int32  `json:"id"`
	Name string `json:"name,omitempty"`
}
