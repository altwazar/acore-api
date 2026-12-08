package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The equipment dictionaries mirror the engine constants; the tests pin down the
// bounds the contract promises (slots 0..19, inventory types 0..28) and the codes the
// measurements on the research server found in the data
// (discovery/endpoint/api/v1/equipment/03-stats.sql, 04-dictionaries.sql).

func TestEquipmentSlotsDictionary(t *testing.T) {
	for code := uint8(0); code <= 19; code++ {
		name, ok := EquipmentSlotName(code)
		require.Truef(t, ok, "slot %d must have a name", code)
		assert.NotEmpty(t, name)
	}
	_, ok := EquipmentSlotName(20)
	assert.False(t, ok, "the other bag slots are not equipment positions")

	entries := EquipmentSlots()
	require.Len(t, entries, 20)
	for i, e := range entries {
		assert.Equal(t, uint8(i), e.Code, "the list is sorted by code")
	}
	assert.Equal(t, "Head", entries[0].Name)
	assert.Equal(t, "Back", entries[14].Name)
	assert.Equal(t, "MainHand", entries[15].Name)
	assert.Equal(t, "Bag1", entries[19].Name)
}

func TestInventoryTypesDictionary(t *testing.T) {
	for code := uint8(0); code <= 28; code++ {
		name, ok := InventoryTypeName(code)
		require.Truef(t, ok, "inventory type %d must have a name", code)
		assert.NotEmpty(t, name)
	}
	_, ok := InventoryTypeName(29)
	assert.False(t, ok)

	entries := InventoryTypes()
	require.Len(t, entries, 29)
	for i, e := range entries {
		assert.Equal(t, uint8(i), e.Code)
	}
	// The pairs of the slot matrix (04-dictionaries.sql section 1): the cloak is type
	// 16, robes are 20, off-hand weapons 22, quivers 27, relics 28.
	for code, name := range map[uint8]string{4: "Body", 16: "Cloak", 20: "Robe", 22: "WeaponOffhand", 27: "Quiver", 28: "Relic"} {
		got, ok := InventoryTypeName(code)
		require.True(t, ok)
		assert.Equal(t, name, got)
	}
}

func TestItemDictionariesCoverTheMeasuredVocabulary(t *testing.T) {
	// Quality: templates carry 0..7 (03-stats.sql section 4).
	for code := uint8(0); code <= 7; code++ {
		_, ok := QualityName(code)
		assert.Truef(t, ok, "quality %d", code)
	}
	_, ok := QualityName(8)
	assert.False(t, ok)

	// Socket masks: exactly 1, 2, 4, 8, 14 occur and nothing else does.
	for _, mask := range []uint8{1, 2, 4, 8, 14} {
		name, ok := SocketColorName(mask)
		require.Truef(t, ok, "mask %d", mask)
		assert.NotEmpty(t, name)
	}
	for _, mask := range []uint8{0, 3, 7, 15} {
		_, ok := SocketColorName(mask)
		assert.Falsef(t, ok, "mask %d is not a socket color", mask)
	}

	// Damage schools: all seven appear on the server's weapons.
	for code := uint8(0); code <= 6; code++ {
		_, ok := DamageTypeName(code)
		assert.Truef(t, ok, "damage type %d", code)
	}

	// The stat types worn on this server (03-stats.sql section 1), as the union over
	// all filled pairs.
	worn := []uint8{3, 4, 5, 6, 7, 12, 13, 14, 15, 18, 21, 30, 31, 32, 35, 36, 37, 38, 43, 44, 45}
	for _, mod := range worn {
		name, ok := StatTypeName(mod)
		require.Truef(t, ok, "stat type %d is worn and must be named", mod)
		assert.NotEmpty(t, name)
	}
	// The engine never defined 2 or 8..11; nothing above 48 is used.
	for _, mod := range []uint8{2, 8, 9, 10, 11, 49} {
		_, ok := StatTypeName(mod)
		assert.Falsef(t, ok, "stat type %d is not defined", mod)
	}
	// The template vocabulary of 04-dictionaries.sql section 1 reaches 48.
	_, ok = StatTypeName(48)
	assert.True(t, ok, "BlockValue closes the ITEM_MOD_* range")

	// The class/subclass pairs of the worn area (03-stats.sql section 6).
	wornPairs := [][2]uint8{
		{1, 0},
		{2, 0}, {2, 1}, {2, 2}, {2, 3}, {2, 4}, {2, 5}, {2, 6}, {2, 7}, {2, 8},
		{2, 10}, {2, 13}, {2, 15}, {2, 16}, {2, 18}, {2, 19},
		{4, 0}, {4, 1}, {4, 2}, {4, 3}, {4, 4}, {4, 6}, {4, 7}, {4, 8}, {4, 9}, {4, 10},
		{11, 2}, {11, 3},
		{12, 0},
	}
	for _, p := range wornPairs {
		name, ok := ItemSubclassName(p[0], p[1])
		require.Truef(t, ok, "class %d subclass %d is worn and must be named", p[0], p[1])
		assert.NotEmpty(t, name)
		name, ok = ItemClassName(p[0])
		require.Truef(t, ok, "class %d", p[0])
		assert.NotEmpty(t, name)
	}
	// A subclass number is only meaningful inside its class.
	_, ok = ItemSubclassName(4, 15)
	assert.False(t, ok, "plate armor has no subclass 15")
	_, ok = ItemSubclassName(17, 0)
	assert.False(t, ok, "class 17 does not exist")
}
