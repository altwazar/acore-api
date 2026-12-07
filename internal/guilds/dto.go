// Package guilds serves GET /api/v1/catalog/guilds: the complete list of guilds
// as {id, name} pairs, the front-end's autocomplete source for the character
// list's ?guildName=/?guildId= filters (stage 6).
//
// Unlike the catalogapi dictionaries this feature reads the database (the guild
// table), so it is a feature package with the usual handler -> service ->
// repository layers, not static Go data - and its endpoint can answer 500. The
// package is also where a later guild card (GET /api/v1/guilds/{id}) will build.
//
// The answer carries only what the directory is for. memberCount, faction, the
// emblem or the creation date belong to the guild card, not to an autocomplete
// list, and the guild table columns that stay in the card (motd, info, BankMoney)
// never appear here at all.
package guilds

// Guild is one entry of /api/v1/catalog/guilds. id is the value for the filter
// ?guildId=, name the label the front-end matches and shows; the pair matches the
// guild block of a character card (characters.GuildRef), so the autocomplete can
// feed both filters of the character list.
type Guild struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// Meta is the meta block of the directory. There is no pagination - the list is
// always complete, like in the catalogapi dictionaries - so meta carries only
// the entry count and the echoed locale (AGENTS.md lowerCamelCase).
type Meta struct {
	Total  int    `json:"total"`
	Locale string `json:"locale"`
}
