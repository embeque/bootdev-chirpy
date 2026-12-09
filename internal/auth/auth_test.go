package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateJWT(t *testing.T) {
	secret1 := "Vg4XvoK/hearXrQgu1MoDpscg6Nt7NhSSS3jT2b4CLRMa4ODARIsHkdhmOia9MaFOMA4TOETJn+2X7Bc9hIxVQ:="
	secret2 := "1mutF1tP9ghwlLa7/kgnQloHjhRuCKVr1BGBbb04L9EUKzyPp7uhLlwhwCt/Yp6bX9NGEmnl+ADXRfViJiIWwg=="

	userId := uuid.New()

	token1, err := MakeJWT(userId, secret1, time.Hour)
	if err != nil {
		t.Errorf("Error making token1: %v", err)
		return
	}
	token2, err := MakeJWT(userId, secret2, time.Hour)
	if err != nil {
		t.Errorf("Error making token2: %v", err)
		return
	}

	// correct
	t.Run("True Validation", func(t *testing.T) {
		gotid, err := ValidateJWT(token1, secret1)
		if err != nil {
			t.Errorf("Error while validating token1: %v", err)
			return
		}

		if gotid != userId {
			t.Errorf("AssertionError: got a different user:\nexpected: %v\ngot: %v", userId, gotid)
		}
	})

	// incorrect
	t.Run("False Validation", func(t *testing.T) {
		_, err := ValidateJWT(token2, secret1)
		if err != nil {
			return
		}
		t.Errorf("Validation Function must have returned the error, but not !!!")
	})
}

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

func TestGetToken(t *testing.T) {
	req, err := http.NewRequest("GET", "example.com", nil)
	if err != nil {
		t.Error("Error creating http request")
		return
	}
	token := "kuchbhi"
	t.Run("Header Exists", func(t *testing.T) {
		req.Header.Add("Authorization", token)
		gottoken, err := GetBearerToken(req.Header)
		if err != nil {
			t.Error("Error geting token from header")
		}
		if token != gottoken {
			t.Errorf("AssertionError: got different tokens:\nexpected: %v\ngot: %v\n", token, gottoken)
		}
	})
	t.Run("Header Don't Exists", func(t *testing.T) {
		req.Header.Del("Authorization")
		_, err := GetBearerToken(req.Header)
		if err != nil {
			// t.Error("Error geting token from header")
			return
		}
		t.Errorf("Got no error while header don't exist: %v", err)
	})
}
