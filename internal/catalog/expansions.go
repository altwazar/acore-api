package catalog

// The expansion values of acore_auth.account.expansion (the ExpansionFlags enum of the
// server): what content the account's characters may use. A WotLK server keeps 2.
const (
	ExpansionVanilla uint8 = 0
	ExpansionTBC     uint8 = 1
	ExpansionWotLK   uint8 = 2

	MaxExpansionValue = ExpansionWotLK
)

// expansions maps the expansion codes to their keys.
var expansions = map[uint8]string{
	ExpansionVanilla: "Vanilla",
	ExpansionTBC:     "BurningCrusade",
	ExpansionWotLK:   "WrathOfTheLichKing",
}

// ExpansionName returns the human readable key for an expansion code.
func ExpansionName(expansion uint8) (string, bool) {
	name, ok := expansions[expansion]
	return name, ok
}
