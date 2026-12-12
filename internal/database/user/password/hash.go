package password

import (
	"crypto/rand"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const (
	maxBcryptInputLen = 71
	saltLength        = 16
)

// Build combines a plain-text password, per-user salt, and application secret,
// truncating to bcrypt's 71-byte input limit.
func Build(plain, salt, secret string) string {
	p := fmt.Sprintf("%s%s%s", plain, salt, secret)
	if len(p) > maxBcryptInputLen {
		p = p[:maxBcryptInputLen]
	}

	return p
}

// Hash produces a bcrypt hash from a plain-text password, salt, and application secret.
func Hash(plain, salt, secret string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(Build(plain, salt, secret)), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

// GenerateSalt returns a cryptographically random 16-character salt suitable for users.salt.
func GenerateSalt() string {
	return rand.Text()[:saltLength]
}

// GenerateTemporary returns a cryptographically random temporary password.
func GenerateTemporary() string {
	return rand.Text()
}
