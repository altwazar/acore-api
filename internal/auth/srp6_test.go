package auth

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The SRP6 pair of one fixture account: the salt, the password and the verifier that
// testdata/seed/15-account-auth.sql stores - the pair a realm would have written for that
// password, i.e. built over the upper-cased halves the server's registration path folds to.
// These are the closest thing the project has to a known-answer test: the pairs were computed by
// this code, so they are self-consistent rather than copied from the game. What they do catch is
// a change of the code - another byte order, another hash or another padding gives another
// verifier, and then neither the seed nor the login endpoint works.
// discovery/endpoint/api/v1/auth/README.md states how to cross-check one pair against a realm
// that really created it, and repeats these hex values as a check of the seeded rows.
var fixtureVectors = []struct {
	username string
	password string
	salt     string
	verifier string
}{
	{"TESTUSER", "passuser",
		"1111111111111111111111111111111111111111111111111111111111111111",
		"DF13160FE529BDA8D35FB1E230499D7D051C579661F7A6ECD1DB180527CDBF29"},
	{"TESTGM", "passgm",
		"1212121212121212121212121212121212121212121212121212121212121212",
		"CF28DF676C3D77DDBB242546F404592FED010DEAE3C6CC0582C282C4E56CE50B"},
	{"TESTADMIN", "passadmin",
		"1313131313131313131313131313131313131313131313131313131313131313",
		"3B719792DE5105889719F4C234564433C76058E235DB626A3FFD4DEAAF1C3B24"},
	{"TESTREALM", "passrealm",
		"1414141414141414141414141414141414141414141414141414141414141414",
		"553684860121D472A469F56F1252749D84AC4CFC332660F274933075DEF3680F"},
	{"TESTLOCKED", "passlocked",
		"1515151515151515151515151515151515151515151515151515151515151515",
		"AA65C4E51F85294170B17CFEAB260F1FBA722F174E82CC6E76E6FBD644852F27"},
	{"TESTBANNED", "passbanned",
		"1616161616161616161616161616161616161616161616161616161616161616",
		"69E33C62BDB1435DCD8108116B3A460B1262F30CEC16AFD4EB46D16777A7AE60"},
	{"TESTEXPIRED", "passexpired",
		"1717171717171717171717171717171717171717171717171717171717171717",
		"489D442C377C5E971BEA133F52F82C9999E666ACF083FC75080635D99ECB897C"},
	{"RNDBOT9001", "passbot",
		"1818181818181818181818181818181818181818181818181818181818181818",
		"D60EEF05E9E04CD1BB565C0E5394C240A76F5B527EEC39A3DFF1B73FF6D2E57E"},
	{"TESTUNFLAG", "passunflag",
		"1919191919191919191919191919191919191919191919191919191919191919",
		"CFEC6EBBA68234532FF2DFC2EDE290E2911578165DDE7E23934D1A59470EF755"},
}

func TestCalculateVerifierMatchesTheFixtures(t *testing.T) {
	for _, tc := range fixtureVectors {
		// The pair the database holds is the folded one: the server's registration path
		// upper-cases both halves before hashing, so a fixture that wants to look like a
		// row a realm created has to be built the same way.
		got := CalculateVerifier(Utf8ToUpperOnlyLatin(tc.username), Utf8ToUpperOnlyLatin(tc.password),
			mustHex(t, tc.salt))

		assert.Equal(t, strings.ToUpper(tc.verifier), strings.ToUpper(hex.EncodeToString(got)),
			"verifier of %s", tc.username)
		assert.Len(t, got, srpVerifierLength, "account.verifier is binary(32)")
	}
}

// PasswordMatches is what the login path calls, so it has to accept exactly the pair the test
// database holds: the spelling of the row and the password a human types.
func TestPasswordMatchesAcceptsTheFixturePasswords(t *testing.T) {
	for _, tc := range fixtureVectors {
		salt := mustHex(t, tc.salt)
		verifier := mustHex(t, tc.verifier)

		require.True(t, PasswordMatches(tc.username, tc.password, salt, verifier), "%s", tc.username)

		// One character more, one less, one changed. This comparison is the whole of the
		// login decision, so a near miss must never pass.
		assert.False(t, PasswordMatches(tc.username, tc.password+"x", salt, verifier), "%s: one more", tc.username)
		assert.False(t, PasswordMatches(tc.username, tc.password[:len(tc.password)-1], salt, verifier), "%s: one less", tc.username)
		assert.False(t, PasswordMatches(tc.username, "x"+tc.password[1:], salt, verifier), "%s: first byte", tc.username)
		assert.False(t, PasswordMatches(tc.username, "", salt, verifier), "%s: empty password", tc.username)
	}
}

// Neither half is case-sensitive: the server's registration path folds name and password to
// upper case before hashing, and the client of this era authenticates the same way, so the
// verifier of TESTADMIN is also the verifier of testadmin / passAdmin.
func TestPasswordMatchesIgnoresCase(t *testing.T) {
	salt := mustHex(t, fixtureVectors[2].salt)
	verifier := mustHex(t, fixtureVectors[2].verifier)

	for _, name := range []string{"TESTADMIN", "testadmin", "TestAdmin"} {
		for _, password := range []string{"passadmin", "PASSADMIN", "pAsSaDmIn"} {
			assert.True(t, PasswordMatches(name, password, salt, verifier), "name %q password %q", name, password)
		}
	}
}

// A row of any other width is a row this code cannot check. binary(32) is what the schema
// declares, and a shorter value must not be compared against a padded guess.
func TestPasswordMatchesRejectsWrongWidths(t *testing.T) {
	salt := mustHex(t, fixtureVectors[0].salt)
	verifier := mustHex(t, fixtureVectors[0].verifier)

	assert.False(t, PasswordMatches("TESTUSER", "passuser", salt[:31], verifier), "short salt")
	assert.False(t, PasswordMatches("TESTUSER", "passuser", append(append([]byte{}, salt...), 0), verifier), "long salt")
	assert.False(t, PasswordMatches("TESTUSER", "passuser", salt, verifier[:31]), "short verifier")
	assert.False(t, PasswordMatches("TESTUSER", "passuser", salt, nil), "no verifier")
	assert.False(t, PasswordMatches("TESTUSER", "passuser", nil, verifier), "no salt")
}

// The zeroed pair the character fixtures use authenticates nothing, not even the empty
// password: an all-zero column is a value like any other, and its verifier is not zero. The
// second case is the exact shape of fixture 9010 (TESTMULTI) - a real salt and a zeroed
// verifier - which is the row the login path really reads for that name.
func TestPasswordMatchesRejectsZeroedRows(t *testing.T) {
	salt := make([]byte, srpSaltLength)
	verifier := make([]byte, srpVerifierLength)

	for _, password := range []string{"", "passuser", "TESTUSER"} {
		assert.False(t, PasswordMatches("RNDBOT0", password, salt, verifier), "password %q", password)
	}

	multiSalt := make([]byte, srpSaltLength)
	for i := range multiSalt {
		multiSalt[i] = 0x1A
	}
	for _, password := range []string{"", "passmulti", "TESTMULTI"} {
		assert.False(t, PasswordMatches("TESTMULTI", password, multiSalt, verifier), "password %q", password)
	}
}

// Every input moves the result: a verifier is not a function of the password alone, which is
// what makes a stolen salt useless without the password and a stolen verifier useless too.
func TestCalculateVerifierDependsOnEveryInput(t *testing.T) {
	base := CalculateVerifier("TESTUSER", "passuser", mustHex(t, fixtureVectors[0].salt))

	assert.NotEqual(t, base, CalculateVerifier("TESTUSER", "passuser", mustHex(t, fixtureVectors[1].salt)), "salt")
	assert.NotEqual(t, base, CalculateVerifier("TESTGUEST", "passuser", mustHex(t, fixtureVectors[0].salt)), "username")
	assert.NotEqual(t, base, CalculateVerifier("TESTUSER", "passuserx", mustHex(t, fixtureVectors[0].salt)), "password")
}

func TestUtf8ToUpperOnlyLatin(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"TestUser", "TESTUSER"},
		{"TESTUSER", "TESTUSER"},
		{"rndbot42", "RNDBOT42"},
		{"pass1234", "PASS1234"},
		// Only basic latin changes case; everything else stays byte for byte, which is
		// what the server's function does and what keeps a multi-byte sequence intact.
		// The ASCII letters around a non-latin letter still fold - the non-latin one is
		// simply left alone.
		{"Пользователь", "Пользователь"},
		{"Ünicode", "ÜNICODE"},
		{"passÉ", "PASSÉ"},
	} {
		assert.Equal(t, tc.want, Utf8ToUpperOnlyLatin(tc.in), "input %q", tc.in)
	}

	assert.Equal(t, []byte{0xD0, 0xBF}, []byte(Utf8ToUpperOnlyLatin("п")), "cyrillic byte pair survives")
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()

	b, err := hex.DecodeString(s)
	require.NoErrorf(t, err, "not hex: %q", s)
	return b
}
