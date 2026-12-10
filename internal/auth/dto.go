package auth

import (
	"time"

	"github.com/altwazar/acore-api/internal/catalog"
)

// AccountCard is the account block both auth endpoints answer. The code fields are the
// numbers from acore_auth, the *Name fields come from internal/catalog (AGENTS.md): the name
// is omitted when the dictionary does not know the code, the code is always reported.
//
// gmlevel keeps the spelling of the database column (account_access.gmlevel) rather than
// "gmLevel": it is one word in the server too, and the pair gmlevel/gmlevelName reads as one
// dictionary entry.
//
// What the card does not carry: the lock state and the bans are login-time facts, answered
// by 403 at the door instead of as fields of a card; account.Flags repeats what gmlevel
// already says (ACCOUNT_FLAG_GM); session_key, totp_secret and the e-mail addresses are
// password material or personal data (discovery/endpoint/api/v1/auth/README.md).
type AccountCard struct {
	ID            uint32  `json:"id"`
	Username      string  `json:"username"`
	GMLevel       uint8   `json:"gmlevel"`
	GMLevelName   *string `json:"gmlevelName,omitempty"`
	IsBot         bool    `json:"isBot"`
	Locale        string  `json:"locale"`
	Expansion     uint8   `json:"expansion"`
	ExpansionName *string `json:"expansionName,omitempty"`

	// JoinDate and LastLoginDate are RFC3339 in UTC; the field is absent when the counter
	// is 0 (an account that never logged in), not null. TimePlayedSeconds is
	// account.totaltime as the server counts it, and it is absent for 0.
	JoinDate          *string `json:"joinDate,omitempty"`
	LastLoginDate     *string `json:"lastLoginDate,omitempty"`
	TimePlayedSeconds *int64  `json:"timePlayedSeconds,omitempty"`
}

// TokenCard is the answer of POST /api/v1/auth/token: the token, how it must be sent, and the
// account it belongs to, so that a client can show who logged in without a second request.
// expiresAt is when the token stops working (API_AUTH_TOKEN_TTL) - there is no way to revoke
// it before that.
type TokenCard struct {
	Token     string      `json:"token"`
	TokenType string      `json:"tokenType"`
	IssuedAt  string      `json:"issuedAt"`
	ExpiresAt string      `json:"expiresAt"`
	Account   AccountCard `json:"account"`
}

// toAccountCard maps the stored state to the contract.
func toAccountCard(a Account) AccountCard {
	card := AccountCard{
		ID:        a.ID,
		Username:  a.Username,
		GMLevel:   a.GMLevel,
		IsBot:     a.IsBot,
		Locale:    a.Locale,
		Expansion: a.Expansion,
	}
	card.GMLevelName = namePtr(catalog.AccessName(a.GMLevel))
	card.ExpansionName = namePtr(catalog.ExpansionName(a.Expansion))
	card.JoinDate = epochPtr(a.JoinEpoch)
	card.LastLoginDate = epochPtr(a.LastLoginEpoch)
	if a.TimePlayed != 0 {
		played := int64(a.TimePlayed)
		card.TimePlayedSeconds = &played
	}
	return card
}

// toTokenCard maps a issued token plus its account to the answer.
func toTokenCard(tok *Token, a Account) TokenCard {
	return TokenCard{
		Token:     tok.Value,
		TokenType: TokenType,
		IssuedAt:  rfc3339(tok.IssuedAt),
		ExpiresAt: rfc3339(tok.ExpiresAt),
		Account:   toAccountCard(a),
	}
}

// namePtr turns a catalog key into an optional field; an unknown code has no key.
func namePtr(name string, known bool) *string {
	if !known {
		return nil
	}
	return &name
}

// epochPtr formats a unix counter as RFC3339 UTC; 0 means "no such moment in the row", which
// the contract writes as an absent field. Formatting is done in Go because the text form of a
// TIMESTAMP column follows the server's session time zone (07-card.sql, 8.1) - the queries
// therefore read UNIX_TIMESTAMP.
func epochPtr(epoch int64) *string {
	if epoch == 0 {
		return nil
	}
	text := rfc3339Epoch(epoch)
	return &text
}

// rfc3339 formats a moment produced by this process (a token's issue and expiry).
func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// rfc3339Epoch formats a unix counter read from the database.
func rfc3339Epoch(epoch int64) string {
	return time.Unix(epoch, 0).UTC().Format(time.RFC3339)
}
