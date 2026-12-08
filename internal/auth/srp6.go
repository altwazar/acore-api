package auth

import (
	"crypto/sha1"
	"crypto/subtle"
	"math/big"
)

// The SRP6 parameters the server authenticates with (SRP6.cpp of AzerothCore). Nothing in
// the database stores a password, reversible or not: account keeps a random 32-byte salt
// and the verifier v = g^x mod N, where x = H(salt || H(username || ":" || password)) and
// the hash is SHA1. Proving that a client knows the password means recomputing v from the
// row's salt and the claimed password, which is what the game's authserver does
// (SRP6::CheckLogin) and what this file does.
//
// N is the 256-bit prime of the SRP specification; the server reads it with
// HexStrToByteArray<32>("894B...9BB7", true), i.e. reversed into little-endian order
// because its BigNumber constructor takes little-endian bytes by default.
var (
	srpN, _ = new(big.Int).SetString("894B645E89E1535BBDAD5B8B290650530801B18EBFBF5E8FAB3C82872A3E9BB7", 16)
	srpG    = big.NewInt(7)
)

// The column widths of acore_auth.account: salt and verifier are binary(32).
const (
	srpSaltLength     = 32
	srpVerifierLength = 32
)

// CalculateVerifier returns the 32 bytes that account.verifier holds for this username,
// password and salt.
//
// Two byte orders differ from the "natural" reading of the formula, and both come from
// BigNumber's default littleEndian = true (BigNumber.h): the SHA1 digest that becomes the
// exponent is read little-endian, and the verifier is written back little-endian,
// zero-padded to 32 bytes. Reading either side big-endian produces a value that matches no
// row in the database.
func CalculateVerifier(username, password string, salt []byte) []byte {
	// x = H(salt || H(username || ":" || password))
	inner := sha1.Sum([]byte(username + ":" + password))
	h := sha1.New()
	h.Write(salt)
	h.Write(inner[:])
	outer := h.Sum(nil)

	x := new(big.Int).SetBytes(reverseBytes(outer[:]))
	v := new(big.Int).Exp(srpG, x, srpN)

	// v < N, so it always fits 32 bytes; big.Int drops the leading zero bytes, the column
	// keeps them, hence the fixed-size copy of the little-endian form.
	out := make([]byte, srpVerifierLength)
	le := reverseBytes(v.Bytes())
	copy(out, le)
	return out
}

// PasswordMatches reports whether password is the password of an account row. The username
// must be the spelling stored in the row, not the one the client typed: the hash was built
// over the stored name. Both sides are upper-cased the way the server upper-cases them
// (Utf8ToUpperOnlyLatin in AccountMgr::CreateAccount), because the hash itself is built over
// the upper-cased pair - WoW of this era authenticates passwords case-insensitively, and the
// game client does the same before it computes its SRP values. Comparison is constant time so
// that a wrong password cannot be found byte by byte.
func PasswordMatches(username, password string, salt, verifier []byte) bool {
	if len(salt) != srpSaltLength || len(verifier) != srpVerifierLength {
		// A row whose columns have another width cannot be checked at all: binary(32) is what
		// the server writes. Exported account rows of the test database hold zero bytes (they
		// came from a dump with the hashes cleared), the login fixtures of
		// testdata/seed/15-account-auth.sql hold real pairs.
		return false
	}
	want := CalculateVerifier(Utf8ToUpperOnlyLatin(username), Utf8ToUpperOnlyLatin(password), salt)
	return subtle.ConstantTimeCompare(want, verifier) == 1
}

// Utf8ToUpperOnlyLatin is the server's Acore::Utf8ToUpperOnlyLatin: only basic latin
// letters change case, every other byte stays as it is. Doing it byte by byte is exactly
// that: UTF-8 continuation and lead bytes are all >= 0x80, so no multi-byte sequence is
// touched and no byte of one can be read as a letter.
func Utf8ToUpperOnlyLatin(s string) string {
	buf := []byte(s)
	changed := false
	for i, c := range buf {
		if c >= 'a' && c <= 'z' {
			buf[i] = c - ('a' - 'A')
			changed = true
		}
	}
	if !changed {
		return s
	}
	return string(buf)
}

func reverseBytes(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[len(b)-1-i] = c
	}
	return out
}
