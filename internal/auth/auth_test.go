package auth

import (
	"testing"
)

func TestHashPassword(t *testing.T) {
	input := "password"
	got, err := HashPassword(input)
	if err != nil {
		t.Errorf("Error returned by hash function: %v", err)
		return
	}
	if got == input {
		t.Errorf("hash failed - same text returned.")
	}
}

func TestCompare(t *testing.T) {
	input := "passwod"
	hash, err := HashPassword("password")
	if err != nil {
		t.Errorf("Error returned by hash function: %v", err)
		return
	}
	same, err := CheckPasswordHash(input, hash)
	if same == true {
		t.Errorf("Compare should return false for different passwords")
	}
}
