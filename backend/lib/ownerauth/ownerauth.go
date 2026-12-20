package ownerauth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrBadHash is returned when OWNER_PASSWORD_HASH is not a hash made by HashPassword.
var ErrBadHash = errors.New("owner password hash is not in the pbkdf2-sha256$iterations$salt$hash form")

const (
	// iterations follows the OWASP advice for PBKDF2-SHA256.
	iterations = 600_000
	keyLength  = 32
	saltLength = 16
	tokenBytes = 32
	prefix     = "pbkdf2-sha256"
)

var b64 = base64.RawStdEncoding

// HashPassword returns a salted PBKDF2-SHA256 hash to store in OWNER_PASSWORD_HASH.
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", prefix, iterations, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether the password matches the stored hash, in constant time.
func VerifyPassword(password, stored string) (bool, error) {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != prefix {
		return false, ErrBadHash
	}
	iter, err := strconv.Atoi(parts[1])
	salt, saltErr := b64.DecodeString(parts[2])
	want, keyErr := b64.DecodeString(parts[3])
	if err != nil || saltErr != nil || keyErr != nil || iter < 1 {
		return false, ErrBadHash
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// NewSessionToken returns a random session token for the cookie, and its hash for the database.
func NewSessionToken() (string, []byte, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken is how a session token is stored, so a database leak gives no working sessions.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// MaskPhone hides the middle of a +234 number, like +234801****601.
func MaskPhone(e164 string) string {
	if len(e164) < 11 {
		return "****"
	}
	return e164[:7] + "****" + e164[len(e164)-3:]
}
