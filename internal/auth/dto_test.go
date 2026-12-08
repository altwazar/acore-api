package auth

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The card is the contract of both auth endpoints, and its optional fields are the part that
// is easy to get wrong: a value the database does not have must be absent from the answer,
// not null (AGENTS.md), and a code the dictionaries do not know must still be reported.
func TestAccountCardNamesWhatTheDictionariesKnow(t *testing.T) {
	for _, tc := range []struct {
		gmlevel       uint8
		gmlevelName   string
		expansion     uint8
		expansionName string
	}{
		{0, "Player", 0, "Vanilla"},
		{1, "Moderator", 1, "BurningCrusade"},
		{2, "GameMaster", 2, "WrathOfTheLichKing"},
		{3, "Administrator", 2, "WrathOfTheLichKing"},
		{4, "Console", 2, "WrathOfTheLichKing"},
	} {
		card := toAccountCard(Account{ID: 1, Username: "X", GMLevel: tc.gmlevel, Expansion: tc.expansion})
		require.NotNil(t, card.GMLevelName, "gmlevel %d", tc.gmlevel)
		assert.Equal(t, tc.gmlevelName, *card.GMLevelName)
		require.NotNil(t, card.ExpansionName, "expansion %d", tc.expansion)
		assert.Equal(t, tc.expansionName, *card.ExpansionName)
	}
}

// A hand-edited row can name a level or an expansion the server does not have. The number is
// the fact, the name is the interpretation: without a key for it the interpretation is
// dropped, the number stays.
func TestAccountCardKeepsUnknownCodesWithoutNames(t *testing.T) {
	card := toAccountCard(Account{ID: 1, Username: "X", GMLevel: 7, Expansion: 5})

	assert.Equal(t, uint8(7), card.GMLevel)
	assert.Nil(t, card.GMLevelName)
	assert.Equal(t, uint8(5), card.Expansion)
	assert.Nil(t, card.ExpansionName)

	body, err := json.Marshal(card)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "gmlevelName")
	assert.NotContains(t, string(body), "expansionName")
	assert.Contains(t, string(body), `"gmlevel":7`)
}

// 0 in a unix counter means "the row has no such moment" - joindate of an old import, an
// account that never logged in - and the answer leaves the field out entirely.
func TestAccountCardOmitsMomentsTheRowDoesNotHave(t *testing.T) {
	card := toAccountCard(Account{ID: 1, Username: "X"})
	assert.Nil(t, card.JoinDate)
	assert.Nil(t, card.LastLoginDate)
	assert.Nil(t, card.TimePlayedSeconds)

	card = toAccountCard(Account{ID: 1, Username: "X", JoinEpoch: 1767614400, LastLoginEpoch: 1777635756, TimePlayed: 3600})
	require.NotNil(t, card.JoinDate)
	assert.Equal(t, "2026-01-05T12:00:00Z", *card.JoinDate)
	require.NotNil(t, card.LastLoginDate)
	assert.Equal(t, "2026-05-01T11:42:36Z", *card.LastLoginDate)
	require.NotNil(t, card.TimePlayedSeconds)
	assert.Equal(t, int64(3600), *card.TimePlayedSeconds)
}

// The card never carries password material, whatever the account struct happens to hold.
func TestAccountCardHasNoSecretFields(t *testing.T) {
	body, err := json.Marshal(toAccountCard(Account{ID: 9001, Username: "TESTUSER", Locale: "enUS", Expansion: 2, JoinEpoch: 1767614400}))
	require.NoError(t, err)

	var fields map[string]any
	require.NoError(t, json.Unmarshal(body, &fields))
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	assert.Equal(t, []string{
		"expansion", "expansionName", "gmlevel", "gmlevelName", "id", "isBot",
		"joinDate", "locale", "username",
	}, keys, "the card of an account that never logged in")
	for _, secret := range []string{"salt", "verifier", "password", "sessionKey", "totp", "email", "locked", "banned"} {
		assert.NotContains(t, fields, secret)
	}
}

func TestTokenCardEchoesTheLifetimeOfTheToken(t *testing.T) {
	tokens, err := NewTokens(testSecret, testIssuer, time.Hour)
	require.NoError(t, err)

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	issued, err := tokens.Issue(Account{ID: 9001, Username: "TESTUSER", Expansion: 2}, now)
	require.NoError(t, err)

	card := toTokenCard(issued, Account{ID: 9001, Username: "TESTUSER", Expansion: 2})
	assert.Equal(t, "Bearer", card.TokenType)
	assert.Equal(t, issued.Value, card.Token)
	assert.Equal(t, "2026-12-08T12:00:00Z", card.IssuedAt)
	assert.Equal(t, "2026-12-08T13:00:00Z", card.ExpiresAt)
	assert.Equal(t, uint32(9001), card.Account.ID)

	body, err := json.Marshal(card)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"expiresAt":"2026-12-08T13:00:00Z"`)
}
