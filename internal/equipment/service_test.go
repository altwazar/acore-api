package equipment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePathID(t *testing.T) {
	id, err := ParsePathID("2507")
	require.NoError(t, err)
	assert.Equal(t, int32(2507), id)

	for _, raw := range []string{"", "abc", "0", "-1", "2507.5", "99999999999999999999"} {
		_, err := ParsePathID(raw)
		assert.Errorf(t, err, "id %q is a bad request", raw)
	}
}

func TestParsePathName(t *testing.T) {
	for _, raw := range []string{"Keles", "KELES", "a", "Twelveletter"} {
		name, err := ParsePathName(raw)
		require.NoErrorf(t, err, "name %q", raw)
		assert.Equal(t, raw, name, "the case is kept as typed")
	}
	for _, raw := range []string{"", "Kel3", "Keeper X", "Жора", "Twelveletterx", "%"} {
		_, err := ParsePathName(raw)
		assert.Errorf(t, err, "name %q is a bad request", raw)
	}
}

// helmRow is a mail helm worn in slot 0: two stats, two sockets with a socket bonus,
// durability - the shape of a real row from the worn area (the values follow the
// measurements in discovery/endpoint/api/v1/equipment/01-sources.sql section 4).
func helmRow() ItemRow {
	return ItemRow{
		Slot: 0, ItemGuid: 296607, ItemEntry: 24227, Name: "Шлем Гумберта",
		Quality: 2, InvType: 1, Icon: "inv_helmet_20",
		ItemLevel: 32, RequiredLevel: 26,
		Durability: 115, MaxDurability: 150,
		Armor:           118,
		Stats:           []Stat{{Type: 7, Value: 8}, {Type: 3, Value: 7}},
		SocketColors:    []uint8{2, 4},
		SocketBonus:     2895,
		SocketBonusName: "+4 Stamina",
		ItemClass:       4,
		ItemSubclass:    3,
	}
}

func TestToItemHelm(t *testing.T) {
	item := toItem(helmRow())

	assert.Equal(t, 0, item.Slot)
	assert.Equal(t, "Head", item.SlotName)
	assert.Equal(t, "Шлем Гумберта", item.Name)
	assert.Equal(t, "inv_helmet_20", item.Icon)
	assert.Equal(t, 2, item.Quality)
	assert.Equal(t, "Uncommon", item.QualityName)
	assert.Equal(t, 1, item.InvType)
	assert.Equal(t, "Head", item.InvTypeName)
	assert.Equal(t, 4, item.ItemClass)
	assert.Equal(t, "Armor", item.ItemClassName)
	assert.Equal(t, 3, item.ItemSubclass)
	assert.Equal(t, "MailArmor", item.ItemSubclassName)
	require.NotNil(t, item.DurabilityCurrent)
	require.NotNil(t, item.DurabilityMax)
	assert.Equal(t, 115, *item.DurabilityCurrent)
	assert.Equal(t, 150, *item.DurabilityMax)
	assert.Equal(t, 118, item.Armor)
	assert.Equal(t, 0, item.Block)
	assert.Nil(t, item.ContainerSlots)
	assert.Nil(t, item.Delay)
	assert.Nil(t, item.Damages)

	assert.Equal(t, []StatDTO{
		{Type: 7, Name: "Stamina", Value: 8},
		{Type: 3, Name: "Agility", Value: 7},
	}, item.Stats)
	assert.Equal(t, []SocketDTO{
		{Color: 2, ColorName: "Red"},
		{Color: 4, ColorName: "Yellow"},
	}, item.Sockets)
	assert.Equal(t, &RefDTO{ID: 2895, Name: "+4 Stamina"}, item.SocketBonus)
	assert.Nil(t, item.Enchant)
	assert.Nil(t, item.RandomProperty)
	assert.Nil(t, item.Set)
}

func TestToItemWeaponAndBag(t *testing.T) {
	// A dagger with the second damage group (Shadowfang's shape) and both reference
	// enchantments at once - the 13 rows of the worn area that carry both.
	weapon := toItem(ItemRow{
		Slot: 15, ItemGuid: 300001, ItemEntry: 1482, Name: "Shadowfang",
		Quality: 1, InvType: 13, Icon: "inv_weapon_dagger_02",
		Durability: 50, MaxDurability: 85,
		Damages: []Damage{
			{Min: 29, Max: 55, Type: 0},
			{Min: 4, Max: 8, Type: 5},
		},
		Delay:            1800,
		EnchantID:        2982,
		EnchantName:      "+30 Attack Power",
		RandomPropertyID: 847,
		PropName:         "of the Eagle",
		ItemClass:        2,
		ItemSubclass:     15,
	})
	assert.Equal(t, "MainHand", weapon.SlotName)
	assert.Equal(t, "Weapon", weapon.InvTypeName)
	assert.Equal(t, "Dagger", weapon.ItemSubclassName)
	assert.Equal(t, []DamageDTO{
		{Min: 29, Max: 55, Type: 0, TypeName: "Physical"},
		{Min: 4, Max: 8, Type: 5, TypeName: "Shadow"},
	}, weapon.Damages)
	require.NotNil(t, weapon.Delay)
	assert.Equal(t, 1800, *weapon.Delay)
	assert.Equal(t, &RefDTO{ID: 2982, Name: "+30 Attack Power"}, weapon.Enchant)
	assert.Equal(t, &RefDTO{ID: 847, Name: "of the Eagle"}, weapon.RandomProperty)

	// A bag: containerSlots is answered, and an item that cannot wear out has no
	// durability pair. A set id lands in set.
	bag := toItem(ItemRow{
		Slot: 19, ItemGuid: 300002, ItemEntry: 14155, Name: "Royal Satchel",
		Quality: 3, InvType: 18, ContainerSlots: 22, MaxDurability: 0,
		Itemset: 270, SetName: "Nemesis Raiment",
		ItemClass: 1, ItemSubclass: 0,
	})
	assert.Equal(t, "Bag1", bag.SlotName)
	require.NotNil(t, bag.ContainerSlots)
	assert.Equal(t, 22, *bag.ContainerSlots)
	assert.Nil(t, bag.DurabilityCurrent)
	assert.Nil(t, bag.DurabilityMax)
	assert.Equal(t, &RefDTO{ID: 270, Name: "Nemesis Raiment"}, bag.Set)
}

// Unknown dictionary codes answer the code alone: the name is omitted, the row is not
// dropped and no zero-name is printed.
func TestToItemUnknownCodes(t *testing.T) {
	item := toItem(ItemRow{
		Slot: 12, ItemGuid: 1, ItemEntry: 1, Name: "Oddity",
		Quality: 9, InvType: 40,
		Stats:        []Stat{{Type: 60, Value: 5}},
		SocketColors: []uint8{7},
		EnchantID:    999999, // id the reference does not name
		ItemClass:    14, ItemSubclass: 3,
	})
	assert.Equal(t, "Trinket1", item.SlotName)
	assert.Equal(t, 9, item.Quality)
	assert.Empty(t, item.QualityName)
	assert.Empty(t, item.InvTypeName)
	assert.Equal(t, "Permanent", item.ItemClassName)
	assert.Empty(t, item.ItemSubclassName, "subclass 3 of class 14 is not defined")
	assert.Equal(t, []StatDTO{{Type: 60, Value: 5}}, item.Stats)
	assert.Equal(t, []SocketDTO{{Color: 7}}, item.Sockets)
	assert.Equal(t, &RefDTO{ID: 999999}, item.Enchant, "an id the reference misses is still answered")
}

func TestServiceGetByID(t *testing.T) {
	repo := &fakeRepository{
		owner: Owner{ID: 2507, Name: "Keles"}, found: true,
		items: []ItemRow{helmRow()},
	}
	svc := NewService(repo)

	data, found, err := svc.GetByID(context.Background(), 2507, "ruRU")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	require.Len(t, data.Items, 1)
	assert.Equal(t, "Шлем Гумберта", data.Items[0].Name)
	assert.Equal(t, "ruRU", repo.lastLocale, "the locale selects the localized name")
}

func TestServiceMissAndFailure(t *testing.T) {
	missing := &fakeRepository{found: false}
	data, found, err := NewService(missing).GetByName(context.Background(), "Nobody", "enUS")
	require.NoError(t, err)
	assert.False(t, found, "an unknown character is a miss, not an error")
	assert.Nil(t, data)
	assert.Equal(t, "Nobody", missing.lastGetName)

	broken := &fakeRepository{err: errors.New("database is down")}
	_, found, err = NewService(broken).GetByID(context.Background(), 2507, "enUS")
	assert.Error(t, err)
	assert.False(t, found)

	itemsBroken := &fakeRepository{owner: Owner{ID: 1, Name: "X"}, found: true, itemsErr: errors.New("the request did not run")}
	_, found, err = NewService(itemsBroken).GetByID(context.Background(), 1, "enUS")
	assert.Error(t, err)
	assert.False(t, found)
}
