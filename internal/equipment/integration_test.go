package equipment

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/equipment"
	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// Integration tests run against the seeded test database (make testdb + make seed);
// without TEST_DB_HOST they skip, exactly like the other features' ones. The expected
// numbers are the fixture coverage written in testdata/seed/README.md and verified by
// discovery/endpoint/api/v1/equipment/05-verify-fixtures.sql: 919 worn rows over all 58
// characters, 487 templates with names in all eight locales, every icon, enchantment,
// suffix and set resolving in the aowow fixtures.

func integrationService(t *testing.T) *Service {
	t.Helper()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		t.Skip("TEST_DB_HOST is not set — the integration tests need make testdb and make seed")
	}
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "3307"
	}
	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "acore"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=true&timeout=5s&readTimeout=15s",
		user, os.Getenv("TEST_DB_PASSWORD"), host, port)

	pool, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, pool.PingContext(ctx))

	return NewService(NewSQLCRepository(gendb.New(pool)))
}

// TestIntegrationEquipmentKeles is the full field set of the worn area on one character:
// dictionary names, a localized-out enUS name, durability, armor and block, one weapon
// with damages and delay, the bag with containerSlots, two applied enchantments and the
// random suffix that two instances carry at once. Every value is a fixture value from
// 05-verify-fixtures.sql section 6.
func TestIntegrationEquipmentKeles(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 2507, "enUS")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	require.Len(t, data.Items, 17)

	// Ordered by slot, every slot named.
	for i := 1; i < len(data.Items); i++ {
		assert.Less(t, data.Items[i-1].Slot, data.Items[i].Slot)
	}
	for _, item := range data.Items {
		assert.NotEmptyf(t, item.SlotName, "slot %d must resolve in the dictionary", item.Slot)
		assert.NotEmptyf(t, item.Icon, "item %d of the fixtures must carry an icon", item.ItemEntry)
	}

	bySlot := map[int]ItemDTO{}
	for _, item := range data.Items {
		bySlot[item.Slot] = item
	}

	helm := bySlot[0]
	assert.Equal(t, "Head", helm.SlotName)
	assert.Equal(t, int32(4724), helm.ItemEntry)
	assert.Equal(t, "Humbert's Helm", helm.Name, "enUS answers the base item_template.name")
	assert.Equal(t, "inv_helmet_20", helm.Icon)
	assert.Equal(t, 2, helm.Quality)
	assert.Equal(t, "Uncommon", helm.QualityName)
	assert.Equal(t, 1, helm.InvType)
	assert.Equal(t, "Head", helm.InvTypeName)
	assert.Equal(t, 4, helm.ItemClass)
	assert.Equal(t, "Armor", helm.ItemClassName)
	assert.Equal(t, 2, helm.ItemSubclass)
	assert.Equal(t, "LeatherArmor", helm.ItemSubclassName)
	assert.Equal(t, 30, helm.ItemLevel)
	assert.Equal(t, 25, helm.RequiredLevel)
	require.NotNil(t, helm.DurabilityCurrent)
	require.NotNil(t, helm.DurabilityMax)
	assert.Equal(t, 39, *helm.DurabilityCurrent)
	assert.Equal(t, 50, *helm.DurabilityMax)
	assert.Equal(t, 76, helm.Armor)
	assert.Equal(t, 0, helm.Block)
	assert.Equal(t, []StatDTO{{Type: 7, Name: "Stamina", Value: 8}, {Type: 3, Name: "Agility", Value: 7}}, helm.Stats)
	assert.Nil(t, helm.Enchant)
	assert.Nil(t, helm.RandomProperty)
	assert.Nil(t, helm.Set)

	// An applied enchantment on the instance (the first enchantments token).
	chain := bySlot[4]
	assert.Equal(t, int32(3733), chain.ItemEntry)
	assert.Equal(t, &RefDTO{ID: 254, Name: "+25 Health"}, chain.Enchant)

	// The random suffix is independent of enchantments: the belt is suffixed and not
	// enchanted, the cape carries a different suffix id with the same name.
	belt := bySlot[5]
	assert.Equal(t, int32(6594), belt.ItemEntry)
	assert.Equal(t, &RefDTO{ID: 1194, Name: "of the Bear"}, belt.RandomProperty)
	assert.Nil(t, belt.Enchant)
	cape := bySlot[14]
	assert.Equal(t, "Back", cape.SlotName)
	assert.Equal(t, &RefDTO{ID: 1185, Name: "of the Bear"}, cape.RandomProperty)

	// The one weapon: damages with the physical school and the swing speed.
	mace := bySlot[15]
	assert.Equal(t, "MainHand", mace.SlotName)
	assert.Equal(t, int32(13048), mace.ItemEntry)
	assert.Equal(t, "Looming Gavel", mace.Name)
	assert.Equal(t, 2, mace.ItemClass)
	assert.Equal(t, "OneHandMace", mace.ItemSubclassName)
	require.Len(t, mace.Damages, 1)
	assert.Equal(t, DamageDTO{Min: 33, Max: 62, Type: 0, TypeName: "Physical"}, mace.Damages[0])
	require.NotNil(t, mace.Delay)
	assert.Equal(t, 2400, *mace.Delay)

	// A shield: the block value is real only here.
	shield := bySlot[16]
	assert.Equal(t, "OffHand", shield.SlotName)
	assert.Equal(t, int32(7002), shield.ItemEntry)
	assert.Equal(t, 642, shield.Armor)
	assert.Equal(t, 13, shield.Block)
	assert.Equal(t, "Shield", shield.InvTypeName)

	// The bag in slot 19: containerSlots, and no durability pair on an item that
	// cannot wear out.
	bag := bySlot[19]
	assert.Equal(t, "Bag1", bag.SlotName)
	assert.Equal(t, int32(41600), bag.ItemEntry)
	assert.Equal(t, 1, bag.ItemClass)
	assert.Equal(t, "Container", bag.ItemClassName)
	assert.Equal(t, "Bag", bag.ItemSubclassName)
	require.NotNil(t, bag.ContainerSlots)
	assert.Equal(t, 22, *bag.ContainerSlots)
	assert.Nil(t, bag.DurabilityCurrent)
	assert.Nil(t, bag.DurabilityMax)
	assert.Nil(t, bag.Set, "Keles wears nothing from a set")
}

// The locale selects item_template_locale.Name; the enUS base column and the ruRU row
// differ, the dictionaries do not care about the locale. The aowow reference names
// (enchant, suffix, set, socket bonus) go through the same loc-column selection over
// their own source - empty loc columns on this server, so loc0 answers for every
// locale (discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql).
func TestIntegrationEquipmentLocalizedNames(t *testing.T) {
	svc := integrationService(t)

	en, found, err := svc.GetByID(t.Context(), 2507, "enUS")
	require.NoError(t, err)
	require.True(t, found)
	ru, found, err := svc.GetByID(t.Context(), 2507, "ruRU")
	require.NoError(t, err)
	require.True(t, found)
	require.Len(t, ru.Items, len(en.Items))

	assert.Equal(t, "Humbert's Helm", en.Items[0].Name)
	assert.Equal(t, "Шлем Гумберта", ru.Items[0].Name)
	assert.Equal(t, en.Items[0].SlotName, ru.Items[0].SlotName, "only names change with the locale")
	for i := range en.Items {
		assert.Equal(t, en.Items[i].ItemGuid, ru.Items[i].ItemGuid, "same rows in both locales")
		assert.Equalf(t, en.Items[i].RandomProperty, ru.Items[i].RandomProperty,
			"the aowow suffix name answers loc0 for ruRU too (item slot %d)", en.Items[i].Slot)
		assert.Equalf(t, en.Items[i].Enchant, ru.Items[i].Enchant,
			"the aowow enchant name answers loc0 for ruRU too (item slot %d)", en.Items[i].Slot)
		assert.Equalf(t, en.Items[i].SocketBonus, ru.Items[i].SocketBonus,
			"the aowow socket-bonus name answers loc0 for ruRU too (item slot %d)", en.Items[i].Slot)
	}
	// Keles wears two suffixed items ("of the Bear"): the probe must see real
	// aowow names, an all-nil comparison would test nothing.
	suffixed := 0
	for _, item := range en.Items {
		if item.RandomProperty != nil {
			suffixed++
		}
	}
	assert.Equal(t, 2, suffixed, "the fixture keeps the suffix probe alive")
}

func TestIntegrationEquipmentByName(t *testing.T) {
	svc := integrationService(t)

	// The case is folded in the query, the answer keeps the server's spelling.
	data, found, err := svc.GetByName(t.Context(), "keles", "ruRU")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	assert.Equal(t, "Шлем Гумберта", data.Items[0].Name)
}

func TestIntegrationEquipmentNotFound(t *testing.T) {
	svc := integrationService(t)

	_, found, err := svc.GetByID(t.Context(), 999999, "enUS")
	require.NoError(t, err)
	assert.False(t, found, "a missing character is a miss, not an error")

	_, found, err = svc.GetByName(t.Context(), "Nobody", "enUS")
	require.NoError(t, err)
	assert.False(t, found)
}

// Adnin (47) wears five socketed items: the color masks decode to the four gem colors
// and each item's socketBonus resolves to its enchantment text.
func TestIntegrationEquipmentSockets(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 47, "enUS")
	require.NoError(t, err)
	require.True(t, found)

	byEntry := map[int32]ItemDTO{}
	for _, item := range data.Items {
		byEntry[item.ItemEntry] = item
	}

	chest := byEntry[43410]
	require.Equal(t, "Moragg's Chestguard", chest.Name)
	assert.Equal(t, []SocketDTO{{Color: 2, ColorName: "Red"}, {Color: 4, ColorName: "Yellow"}}, chest.Sockets)
	assert.Equal(t, &RefDTO{ID: 3310, Name: "+6 Intellect"}, chest.SocketBonus)

	hands := byEntry[43287]
	assert.Equal(t, []SocketDTO{{Color: 4, ColorName: "Yellow"}}, hands.Sockets)
	assert.Equal(t, &RefDTO{ID: 2869, Name: "+4 Intellect"}, hands.SocketBonus)

	// Every socketed fixture item answers a bonus with a name (section 2 of the verify
	// file: all 58 fixture socket bonuses resolve).
	for _, item := range data.Items {
		if len(item.Sockets) > 0 {
			require.NotNilf(t, item.SocketBonus, "item %d is socketed and must carry a bonus", item.ItemEntry)
			assert.NotEmptyf(t, item.SocketBonus.Name, "bonus %d must resolve in the reference", item.SocketBonus.ID)
		}
	}
}

// Elrothos (469) wears seven items of two sets: each set id resolves to its name, and
// items of different sets on one character answer their own set.
func TestIntegrationEquipmentSets(t *testing.T) {
	svc := integrationService(t)

	data, found, err := svc.GetByID(t.Context(), 469, "enUS")
	require.NoError(t, err)
	require.True(t, found)

	sets := map[int32]*RefDTO{}
	setCount := 0
	for _, item := range data.Items {
		if item.Set != nil {
			setCount++
			sets[item.ItemEntry] = item.Set
		}
	}
	assert.Equal(t, 7, setCount, "seven set items in the fixtures")
	assert.Equal(t, &RefDTO{ID: 819, Name: "Frostsavage Battlegear"}, sets[43971])
	assert.Equal(t, &RefDTO{ID: 764, Name: "Duskweaver"}, sets[41554])
}

// handlerIntegrationRouter mounts the feature over the real database the way app.go does.
func handlerIntegrationRouter(t *testing.T) *gin.Engine {
	t.Helper()

	r := httpx.NewRouter(httpx.Options{Logger: testLogger()})
	NewHandler(integrationService(t), "enUS", testLogger()).Register(r)
	return r
}

// The whole HTTP contract over the fixtures: envelope, locale echo in meta, the ruRU
// name in the JSON, and the 404 problem body.
func TestIntegrationEquipmentRoutes(t *testing.T) {
	r := handlerIntegrationRouter(t)

	w := getRoute(r, "/api/v1/characters/2507/equipment?locale=ruRU")
	require.Equal(t, http.StatusOK, w.Code)
	body := decodeBody(t, w)

	var meta Meta
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, Meta{Locale: "ruRU"}, meta)

	var data Response
	require.NoError(t, json.Unmarshal(body["data"], &data))
	assert.Equal(t, int32(2507), data.CharacterID)
	assert.Equal(t, "Keles", data.CharacterName)
	require.Len(t, data.Items, 17)
	assert.Equal(t, "Шлем Гумберта", data.Items[0].Name)

	// The by-name route reaches the same answer; no ?locale= means the configured default.
	w = getRoute(r, "/api/v1/characters/by-name/Keles/equipment")
	require.Equal(t, http.StatusOK, w.Code)
	body = decodeBody(t, w)
	require.NoError(t, json.Unmarshal(body["meta"], &meta))
	assert.Equal(t, "enUS", meta.Locale)
	require.NoError(t, json.Unmarshal(body["data"], &data))
	assert.Equal(t, "Humbert's Helm", data.Items[0].Name)

	w = getRoute(r, "/api/v1/characters/999999/equipment")
	require.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, "Character with id 999999 not found", problem.Detail)
}
