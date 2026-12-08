package catalog

// The security levels of acore_auth.account_access.gmlevel (the AccountTypes enum of the
// server, Common.h). An account with no account_access row has level 0: the server reads
// the level with AccountMgr::GetSecurity, which falls back to SEC_PLAYER when the account
// has no grant row.
//
// RealmID in account_access says which realm the grant applies to; -1 is every realm, and
// a single-realm server such as the research one grants only -1 (discovery/endpoint/api/v1/auth/README.md).
const (
	AccessPlayer        uint8 = 0
	AccessModerator     uint8 = 1
	AccessGameMaster    uint8 = 2
	AccessAdministrator uint8 = 3
	AccessConsole       uint8 = 4 // the highest level the server knows

	MaxAccessValue = AccessConsole
)

// accessLevels maps the security level codes to their keys.
var accessLevels = map[uint8]string{
	AccessPlayer:        "Player",
	AccessModerator:     "Moderator",
	AccessGameMaster:    "GameMaster",
	AccessAdministrator: "Administrator",
	AccessConsole:       "Console",
}

// AccessName returns the human readable key for a security level code.
func AccessName(level uint8) (string, bool) {
	name, ok := accessLevels[level]
	return name, ok
}
