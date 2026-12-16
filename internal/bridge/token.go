package bridge

import (
	"crypto/rand"
	"encoding/base32"
	"regexp"
	"strings"
)

// TokenPrefix starts every session token, so one is easy to tell from an
// agent's own session ID.
const TokenPrefix = "nt_"

var tokenPattern = regexp.MustCompile(`^` + TokenPrefix + `[a-z2-7]{16}$`)

// ValidToken reports whether id has the format minted by NewToken.
func ValidToken(id string) bool { return tokenPattern.MatchString(id) }

// NewToken mints a session token: nt_ and 16 random lower-case base32
// characters (80 bits), safe as a file name and in a header.
func NewToken() string {
	buf := make([]byte, 10)
	rand.Read(buf)
	return TokenPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf))
}
