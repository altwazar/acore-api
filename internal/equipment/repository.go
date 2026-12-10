package equipment

import (
	"context"
	"database/sql"
	"errors"

	gendb "github.com/altwazar/acore-api/db/gen/equipment"
	"github.com/altwazar/acore-api/internal/catalog"
)

// Owner is the character an equipment answer belongs to.
type Owner struct {
	ID   int32
	Name string
}

// Damage is one filled damage group of the template.
type Damage struct {
	Min, Max float64
	Type     uint8
}

// Stat is one filled (stat_type_i, stat_value_i) pair.
type Stat struct {
	Type  uint8
	Value int32
}

// ItemRow is the repository's view of one equipped item: the generated row with the
// nullable wrappers unwrapped and the ten stat pairs and two damage groups folded into
// slices, so the service maps plain values. The fold keeps the zero pairs out; the
// service only adds names and shapes the JSON.
type ItemRow struct {
	Slot             uint8
	ItemGuid         uint32
	ItemEntry        int32
	Name             string
	Quality          uint8
	InvType          uint8
	Icon             string
	ItemLevel        uint16
	RequiredLevel    uint8
	Durability       uint16
	MaxDurability    uint16
	Armor            uint32
	Block            uint32
	Damages          []Damage
	Delay            uint16
	ContainerSlots   uint8
	Stats            []Stat
	SocketColors     []uint8
	SocketBonus      int32
	SocketBonusName  string
	EnchantID        int32
	EnchantName      string
	RandomPropertyID int32
	PropName         string
	Itemset          int32
	SetName          string
	ItemClass        uint8
	ItemSubclass     uint8
}

// Repository is the data layer of the feature: the character lookup of the two routes
// and the single joined equipment query. The lookups answer ok=false for a character
// that does not exist (sql.ErrNoRows is a miss, not an error), mirroring the card
// routes; the equipment query answers an empty slice for a character wearing nothing.
// locale is the SQL's own parameter: it selects the item_template_locale row for the
// item name, and its aowow column position (catalog.AowowLocIndex, computed here where
// the SQL shape is known) selects the loc column of the reference names.
type Repository interface {
	CharacterByID(ctx context.Context, id int32) (Owner, bool, error)
	CharacterByName(ctx context.Context, name string) (Owner, bool, error)
	Items(ctx context.Context, characterID int32, locale string) ([]ItemRow, error)
}

type sqlcRepository struct{ q *gendb.Queries }

func NewSQLCRepository(q *gendb.Queries) Repository { return &sqlcRepository{q: q} }

func (r *sqlcRepository) CharacterByID(ctx context.Context, id int32) (Owner, bool, error) {
	row, err := r.q.GetEquipmentCharacterByID(ctx, uint32(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Owner{}, false, nil
		}
		return Owner{}, false, err
	}
	return Owner{ID: int32(row.ID), Name: row.Name}, true, nil
}

func (r *sqlcRepository) CharacterByName(ctx context.Context, name string) (Owner, bool, error) {
	row, err := r.q.GetEquipmentCharacterByName(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Owner{}, false, nil
		}
		return Owner{}, false, err
	}
	return Owner{ID: int32(row.ID), Name: row.Name}, true, nil
}

func (r *sqlcRepository) Items(ctx context.Context, characterID int32, locale string) ([]ItemRow, error) {
	rows, err := r.q.ListEquipmentByGuid(ctx, gendb.ListEquipmentByGuidParams{
		LocIndex: catalog.AowowLocIndex(locale),
		Locale:   locale,
		Guid:     uint32(characterID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]ItemRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, itemRow(row))
	}
	return out, nil
}

// itemRow unfolds the generated row. itemEntry is nullable in item_instance, but the
// INNER JOIN to item_template already dropped any row without a usable entry, so the
// wrapper is unwrapped on the assumption that it is valid - a NULL would leave 0.
func itemRow(row gendb.ListEquipmentByGuidRow) ItemRow {
	item := ItemRow{
		Slot:             row.Slot,
		ItemGuid:         row.ItemGuid,
		ItemEntry:        row.Itementry.Int32,
		Name:             row.Name,
		Quality:          row.Quality,
		InvType:          row.InvType,
		Icon:             row.Icon,
		ItemLevel:        row.ItemLevel,
		RequiredLevel:    row.ReqLevel,
		Durability:       row.Durability,
		MaxDurability:    row.MaxDurability,
		Armor:            row.Armor,
		Block:            row.Block,
		Delay:            row.Delay,
		ContainerSlots:   row.ContainerSlots,
		SocketBonus:      row.SocketBonus,
		SocketBonusName:  row.SocketBonusName.String,
		EnchantID:        int32(row.EnchantID),
		EnchantName:      row.EnchantName.String,
		RandomPropertyID: int32(row.RandomPropertyID),
		PropName:         row.PropName.String,
		Itemset:          int32(row.Itemset),
		SetName:          row.SetName.String,
		ItemClass:        row.ItemClass,
		ItemSubclass:     row.ItemSubclass,
	}

	// Damage groups in template order; an empty group is min 0 and max 0 together
	// (03-stats.sql section 2 counts the groups that way).
	if row.DmgMin1 != 0 || row.DmgMax1 != 0 {
		item.Damages = append(item.Damages, Damage{Min: row.DmgMin1, Max: row.DmgMax1, Type: row.DmgType1})
	}
	if row.DmgMin2 != 0 || row.DmgMax2 != 0 {
		item.Damages = append(item.Damages, Damage{Min: row.DmgMin2, Max: row.DmgMax2, Type: row.DmgType2})
	}

	// Stat pairs in template order, the empty ones (type 0) dropped. Only the first
	// six pairs are ever filled on this server, but all ten are read (03-stats.sql
	// section 1).
	types := [10]uint8{row.StatType1, row.StatType2, row.StatType3, row.StatType4, row.StatType5,
		row.StatType6, row.StatType7, row.StatType8, row.StatType9, row.StatType10}
	values := [10]int32{row.StatValue1, row.StatValue2, row.StatValue3, row.StatValue4, row.StatValue5,
		row.StatValue6, row.StatValue7, row.StatValue8, row.StatValue9, row.StatValue10}
	for i, t := range types {
		if t != 0 {
			item.Stats = append(item.Stats, Stat{Type: t, Value: values[i]})
		}
	}

	// Socket color masks, the zero ("no socket") masks dropped. The generated type
	// is int8 because the column is a signed tinyint; masks are 1,2,4,8,14 and fit
	// uint8 (04-dictionaries.sql section 5).
	for _, c := range [3]int8{row.SocketColor1, row.SocketColor2, row.SocketColor3} {
		if c != 0 {
			item.SocketColors = append(item.SocketColors, uint8(c))
		}
	}

	return item
}
