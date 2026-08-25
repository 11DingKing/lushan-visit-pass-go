package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	encoded, err := HashPassword("correct-horse-7")
	if err != nil {
		t.Fatal(err)
	}
	if encoded == "correct-horse-7" {
		t.Fatal("password was stored in plaintext")
	}
	if !strings.HasPrefix(encoded, "$2") {
		t.Fatalf("unexpected hash format: %q", encoded)
	}
	if err := VerifyPassword(encoded, "correct-horse-7"); err != nil {
		t.Fatalf("verify correct password: %v", err)
	}
	if err := VerifyPassword(encoded, "incorrect-horse-7"); err == nil {
		t.Fatal("incorrect password accepted")
	}
	second, err := HashPassword("correct-horse-7")
	if err != nil {
		t.Fatal(err)
	}
	if second == encoded {
		t.Fatal("bcrypt hashes reused a salt")
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name, password string
		valid          bool
	}{
		{"valid punctuation", "long-enough!", true},
		{"valid digit", "correcthorse7", true},
		{"too short", "short-1", false},
		{"too long", strings.Repeat("a", 128) + "1", false},
		{"leading space", " long-enough-1", false},
		{"trailing space", "long-enough-1 ", false},
		{"letters only", "onlylettershere", false},
		{"digits only", "123456789012", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidatePassword(test.password)
			if test.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !test.valid && err == nil {
				t.Fatal("invalid password accepted")
			}
		})
	}
}

func TestVerifyPasswordRejectsIncompleteCredentials(t *testing.T) {
	if err := VerifyPassword("", "password"); err == nil {
		t.Fatal("empty encoding accepted")
	}
	if err := VerifyPassword("hash", ""); err == nil {
		t.Fatal("empty password accepted")
	}
}

func TestNewTokenIsOpaqueAndHashStable(t *testing.T) {
	plain, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 40 {
		t.Fatalf("token too short: %d", len(plain))
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d", len(hash))
	}
	if strings.Contains(hash, plain) || strings.Contains(plain, hash) {
		t.Fatal("token and hash expose each other")
	}
	if got := HashToken(plain); got != hash {
		t.Fatalf("HashToken = %s, want %s", got, hash)
	}
	plain2, hash2, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if plain2 == plain || hash2 == hash {
		t.Fatal("generated duplicate session token")
	}
}

func TestHashTokenKnownValue(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Fatalf("HashToken(abc) = %s", got)
	}
}
