package catalog

// Bot types: acore_playerbots.playerbots_account_type.account_type says how a bot
// account was created. The numbers live in the column comment of db/schema (0
// unassigned, 1 RNDbot, 2 AddClass) and nowhere else in the database, so the words
// are ours (discovery/endpoint/api/v1/characters/08-dictionaries.sql, 4). The
// server's own default is 1 for rndbot accounts; the research roster has 200 rows of
// type 1 and 50 of type 2, and no row of type 0 - the unassigned label is there
// because the column can carry it, not because data does.

// botTypes maps account_type. isBot is not here: that flag is the account name rule
// (account.username LIKE 'rndbot%', service.go) and does not need a dictionary.
var botTypes = map[uint8]string{
	0: "Unassigned",
	1: "RNDbot",
	2: "AddClass",
}

// BotTypeName returns the label of a playerbots_account_type.account_type code.
func BotTypeName(accountType uint8) (string, bool) {
	name, ok := botTypes[accountType]
	return name, ok
}
