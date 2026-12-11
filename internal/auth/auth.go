package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/alexedwards/argon2id"
)

func MakeRefreshToken() string {
	bytes := make([]byte, 32)

	if _, err := rand.Read(bytes); err != nil {
		log.Printf("Error while reading the random bytes: %v", err)
		return ""
	}

	token := hex.EncodeToString(bytes)
	return token
}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	claim := jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresIn)),
		Subject:   userID.String(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claim)
	// secret, err := token.SignedString(tokenSecret)
	secret, err := token.SignedString([]byte(tokenSecret))
	if err != nil {
		return "", fmt.Errorf("error creating signed string: %v", err)
	}

	return secret, nil
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	// parser := jwt.Parser{}
	// parser.Parse(tokenString, func (token *jwt.Token)([]byte, error){
	// 	return []byte("abc"), nil
	// })
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(t *jwt.Token) (any, error) {
		return []byte(tokenSecret), nil
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	if !token.Valid {
		return uuid.UUID{}, nil
	}

	userid, err := token.Claims.GetSubject()
	if err != nil {
		return uuid.UUID{}, err
	}

	uid, err := uuid.Parse(userid)
	if err != nil {
		return uuid.UUID{}, err
	}
	return uid, nil
}

func HashPassword(password string) (string, error) {
	params := argon2id.Params{
		Memory:      16,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   16,
	}
	hash, err := argon2id.CreateHash(password, &params)
	if err != nil {
		return "", fmt.Errorf("Error creating hash of password: %v", err)
	}
	return hash, nil
}

func CheckPasswordHash(password, hash string) (bool, error) {
	match, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		return false, fmt.Errorf("Error comparing password and hash: %v", err)
	}
	return match, nil
}

// works on assumption that there is not space on the end
func GetBearerToken(headers http.Header) (string, error) {
	token := headers.Get("Authorization")
	if token == "" {
		return token, fmt.Errorf("'Authorization' header not found")
	}

	// formaterror := fmt.Errorf("'Authorization' header, incorrect format")

	// token, ok := strings.CutPrefix(token, "Bearer")
	// if !ok {
	// 	return "", formaterror
	// }

	parts := strings.Split(token, " ")
	token = parts[len(parts)-1]

	return strings.TrimSpace(token), nil
}

func GetAPIKey(headers http.Header) (string, error) {
	api := headers.Get("Authorization")
	if api == "" {
		return api, fmt.Errorf("'Authorization' header not found")
	}

	parts := strings.Split(api, " ")
	api = parts[len(parts)-1]

	return strings.TrimSpace(api), nil
}
