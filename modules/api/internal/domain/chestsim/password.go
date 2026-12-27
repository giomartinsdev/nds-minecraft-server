package chestsim

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"
)

// HashPassword produces the same `base64(salt):base64(sha256(salt||password))`
// format used by ChestLockLite 1.3.0. Keeping the legacy format means every
// migrated lock keeps working without forcing its owner to set a new password.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return encodeHash(salt, password), nil
}

func encodeHash(salt []byte, password string) string {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	return base64.StdEncoding.EncodeToString(salt) + ":" +
		base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// VerifyPassword accepts both the salted format and a legacy plain-text value
// (ChestLockLite fell back to plain equality when the stored value was not
// hashed).
func VerifyPassword(password, stored string) bool {
	parts := strings.SplitN(stored, ":", 2)
	if len(parts) != 2 {
		return subtle.ConstantTimeCompare([]byte(password), []byte(stored)) == 1
	}
	salt, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	got := h.Sum(nil)
	return subtle.ConstantTimeCompare(got, want) == 1
}
