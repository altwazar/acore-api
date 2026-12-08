// Package catalogapi serves the enum dictionaries of internal/catalog over HTTP:
// GET /api/v1/catalog/{races,classes,genders} (stage 6) and the equipment slot and
// inventory type dictionaries (stage 9). The front-end builds its filter selects from
// these lists (value = code, label = name), so the UI stops hardcoding the reference
// data and matches the backend dictionary.
//
// The package lives next to catalog, not inside it: httpx already imports catalog
// for the locale allowlist, and this HTTP layer imports httpx for the envelope and
// the problem responses - a handler inside catalog would close that import cycle.
//
// There is no repository layer: the dictionaries are static Go data, the endpoint
// never reads the database. The names are the English dictionary keys - the server
// ships no localized tables for races, classes or genders - so ?locale= is only
// validated and echoed in meta, exactly like in the character list.
package catalogapi

// RaceDTO is one entry of /api/v1/catalog/races. code is the value for the filter
// ?race=, name the label; faction follows from the race (AGENTS.md: the DB has no
// faction column).
type RaceDTO struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Faction string `json:"faction"`
}

// EntryDTO is one entry of the plain code/name dictionaries (classes, genders,
// equipment slots, inventory types).
type EntryDTO struct {
	Code int    `json:"code"`
	Name string `json:"name"`
}

// Meta is the meta block of a reference list. There is no pagination - the lists
// are static and always complete - so meta only carries the entry count and the
// echoed locale (AGENTS.md lowerCamelCase).
type Meta struct {
	Total  int    `json:"total"`
	Locale string `json:"locale"`
}
