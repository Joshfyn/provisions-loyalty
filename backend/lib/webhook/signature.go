package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"hash"
	"strings"
)

// Signature headers.
const (
	MetaSignatureHeader   = "X-Hub-Signature-256"
	TermiiSignatureHeader = "X-Termii-Signature"
)

// VerifyMeta checks Meta's X-Hub-Signature-256: "sha256=" and the hex HMAC-SHA256 of the raw body with the app secret.
func VerifyMeta(body []byte, header, appSecret string) bool {
	sig, ok := strings.CutPrefix(header, "sha256=")
	return ok && verify(sha256.New, body, sig, appSecret)
}

// VerifyTermii checks the hex HMAC-SHA512 of the raw body with the Termii webhook secret.
// Confirm this scheme against the Termii dashboard before going live.
func VerifyTermii(body []byte, header, secret string) bool {
	return verify(sha512.New, body, header, secret)
}

func verify(newHash func() hash.Hash, body []byte, hexSig, secret string) bool {
	if secret == "" || hexSig == "" {
		return false
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return false
	}
	mac := hmac.New(newHash, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// SignMeta returns the X-Hub-Signature-256 value for a body, for tests and local tools.
func SignMeta(body []byte, appSecret string) string {
	return "sha256=" + sign(sha256.New, body, appSecret)
}

// SignTermii returns the X-Termii-Signature value for a body, for tests and local tools.
func SignTermii(body []byte, secret string) string {
	return sign(sha512.New, body, secret)
}

func sign(newHash func() hash.Hash, body []byte, secret string) string {
	mac := hmac.New(newHash, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
