package password

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestBuild(t *testing.T) {
	tests := []struct {
		name     string
		plain    string
		salt     string
		secret   string
		expected string
	}{
		{
			name:     "Concatenates short inputs without truncation",
			plain:    "pass",
			salt:     "salt123456789012",
			secret:   "secret",
			expected: "passsalt123456789012secret",
		},
		{
			name:     "Truncates combined input at 71 bytes",
			plain:    strings.Repeat("p", 30),
			salt:     strings.Repeat("s", 16),
			secret:   strings.Repeat("k", 40),
			expected: strings.Repeat("p", 30) + strings.Repeat("s", 16) + strings.Repeat("k", 25),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Build(tt.plain, tt.salt, tt.secret)
			assert.Equal(t, tt.expected, got)
			assert.LessOrEqual(t, len(got), maxBcryptInputLen)
		})
	}
}

func TestHashAndVerify(t *testing.T) {
	salt := GenerateSalt()
	temp := GenerateTemporary()
	secret := "sgc-super-secret-key"

	assert.Len(t, salt, 16)
	assert.NotEmpty(t, temp)
	assert.NotEqual(t, GenerateTemporary(), temp)

	hashed, err := Hash(temp, salt, secret)
	require.NoError(t, err)
	assert.NotEmpty(t, hashed)
	assert.NotEqual(t, temp, hashed)

	assert.NoError(t, bcrypt.CompareHashAndPassword([]byte(hashed), []byte(Build(temp, salt, secret))))
	assert.Error(t, bcrypt.CompareHashAndPassword([]byte(hashed), []byte(Build("wrong-password", salt, secret))))
}
