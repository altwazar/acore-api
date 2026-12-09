// Package talents answers GET /api/v1/characters/{id}/talents and
// GET /api/v1/characters/by-name/{name}/talents: the two talent builds of a character,
// which of them is active, and the talents learned in each (stage 10,
// discovery/endpoint/api/v1/talents/).
//
// One row of character_talent is one learned talent at its highest rank - the stored
// spell is the rank the character reached - and its price is aowow_talents.rank of that
// spell, the same rule the card's talents block uses
// (discovery/endpoint/api/v1/characters/10-talent-points.sql). The answer therefore
// reports rank/maxRank per talent and points as the sum of ranks; the sums of a spec
// must equal the points the card reports for the same character.
//
// Builds are the TAB_1 = 1 / TAB_2 = 2 bits of specMask; a row with bit 3 belongs to
// both builds and is reported in both. hasSecondBuild and activeSpec come from the two
// talent group columns of characters, exactly as the card reads them
// (discovery/endpoint/api/v1/characters/11-active-spec.sql).
//
// The answer carries no texts, so there is nothing to localize here (the aowow loc
// columns are measured in discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql
// and localized by the catalog endpoint when they get translations); ?locale= is
// validated and echoed - the card's talent block behaves the same way. Tree names and
// the tree art names are the dictionaries of internal/catalog; the answer carries no
// tree name, the front reads the catalog endpoint.
package talents

// Response is the data block of both routes: the character the talents were read for
// and its builds. There is no pagination - a build holds at most thirty talents. The
// specs array is empty for a character that has learned nothing (a level 1 character),
// which is a valid answer, not a 404: only the owner lookup can miss.
type Response struct {
	CharacterID    int32  `json:"characterId"`
	CharacterName  string `json:"characterName"`
	Class          int    `json:"class"`
	ClassName      string `json:"className,omitempty"`
	HasSecondBuild bool   `json:"hasSecondBuild"`
	// ActiveSpec is the build the character stands in, in the numbering of
	// specs[].spec (the specMask bit, so 1 or 2). It is absent when the character
	// has one talent group - the same rule as the card's activeSpec.
	ActiveSpec *int      `json:"activeSpec,omitempty"`
	Specs      []SpecDTO `json:"specs"`
}

// Meta is the meta block of the answer: only the echoed locale, the list has no
// pagination and a fixed ordering (spec, then tree tab, then tree position).
type Meta struct {
	Locale string `json:"locale"`
}

// SpecDTO is one talent build: its number (the specMask bit), whether it is the one
// the character stands in, the points spent and the trees those points stand in.
// A build appears as soon as one talent row carries its bit; the trees of a build are
// ordered by tab and carry their own points.
type SpecDTO struct {
	Spec   int       `json:"spec"`
	Active bool      `json:"active"`
	Points int       `json:"points"`
	Trees  []TreeDTO `json:"trees"`
}

// TreeDTO is one talent tree of a build: the tab number inside the class (0/1/2, the
// name is the catalog's) and the talents of this build in that tree, ordered by tree
// position (row, col) as the query returns them.
type TreeDTO struct {
	Tab     int         `json:"tab"`
	Points  int         `json:"points"`
	Talents []TalentDTO `json:"talents"`
}

// TalentDTO is one learned talent. talentId is aowow_talents.id - the node the catalog
// endpoint describes - and spellId is the stored spell of the learned rank, so a client
// can tell rank 1 of Blessing of Might (20101) from rank 5 (20105). rank/maxRank are the
// learned rank and the highest rank the talent has; points spent on the talent equal
// rank (01-character-talents.sql, 1).
type TalentDTO struct {
	TalentID int32  `json:"talentId"`
	SpellID  uint32 `json:"spellId"`
	Rank     int    `json:"rank"`
	MaxRank  int    `json:"maxRank"`
}
