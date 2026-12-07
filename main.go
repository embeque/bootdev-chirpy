package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/embeque/bootdev-chirpy/internal/auth"
	"github.com/embeque/bootdev-chirpy/internal/database"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Email     string    `json:"email"`
	// HashedPassword string `json:"password"`
}
type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

type apiConfig struct {
	fileserverHits atomic.Int32
	DBQueries      *database.Queries
	PLATFORM       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, req)
	})
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, req *http.Request) {
	count := cfg.fileserverHits.Load()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	data := fmt.Appendf(nil, `<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`, count)
	w.Write(data)
}

func (cfg *apiConfig) handlerReset(w http.ResponseWriter, req *http.Request) {
	cfg.fileserverHits.Store(0)

	if cfg.PLATFORM != "dev" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	cfg.DBQueries.DeleteUsers(req.Context())

	w.WriteHeader(http.StatusOK)
}

func RespondWithError(w http.ResponseWriter, code int, msg string) {
	jerr := struct {
		Error string `json:"error"`
	}{
		Error: msg,
	}

	if err := RespondWithJSON(w, code, jerr); err != nil {
		w.WriteHeader(http.StatusNotAcceptable)
		log.Printf("Error marshalling the json: %v", err)
	}
}

func RespondWithJSON[T any](w http.ResponseWriter, code int, payload T) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(data)
	return nil
}

func decodeRequestBody[T any](req *http.Request) (T, error) {
	var payload T
	err := json.NewDecoder(req.Body).Decode(&payload)
	return payload, err
}
func replaceCaseInsensitive(text, oldSub, newSub string) string {
	// Escape regex metacharacters and prepend the (?i) flag
	pattern := "(?i)" + regexp.QuoteMeta(oldSub)
	re := regexp.MustCompile(pattern)

	// Use ReplaceAllLiteralString so '$' in newSub isn't treated as a capture group
	return re.ReplaceAllLiteralString(text, newSub)
}

func validateParams(params database.CreateChirpParams) (database.CreateChirpParams, error) {
	body := params.Body
	empty := database.CreateChirpParams{}

	// Validations
	if len(body) > 140 {
		errMsg := "Length of chirp body is more than 140 characters"
		// RespondWithError(w, 400, errMsg)
		return empty, fmt.Errorf("ValidationError: %s", errMsg)
	}

	// Cleaning
	var replc string = "****"

	body = replaceCaseInsensitive(body, "kerfuffle", replc)
	body = replaceCaseInsensitive(body, "sharbert", replc)
	body = replaceCaseInsensitive(body, "fornax", replc)
	params.Body = body

	// Responding
	// RespondWithJSON(w, http.StatusCreated, chirp)

	return params, nil

}

// func getJson(obj any) []byte {
// 	var result []byte
// 	result, err := json.Marshal(obj)
// 	if err != nil {
// 		// returning empty bytes
// 		return result
// 	}
// 	return result
// }

func (cfg *apiConfig) handlerUserCreation(w http.ResponseWriter, req *http.Request) {
	userdata, err := decodeRequestBody[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](req)
	if err != nil {
		log.Printf("Error decoding the user for creation: %v", err)
		w.WriteHeader(400)
		return
	}
	email := userdata.Email
	pass := userdata.Password
	hash, err := auth.HashPassword(pass)
	if err != nil {
		log.Printf("Error creating hash of password: %v", err)
		w.WriteHeader(400)
		return
	}

	userparams := database.CreateUserParams{
		Email:          email,
		HashedPassword: hash,
	}

	user, err := cfg.DBQueries.CreateUser(req.Context(), userparams)
	if err != nil {
		log.Printf("Error creating user in database: %v", err)
		w.WriteHeader(400)
		return
	}

	// due to mapping of user struct to json keys
	// can also change the config of sqlc to generate json code with it
	jsonuser := User{
		ID:        uuid.UUID(user.ID),
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
		Email:     user.Email,
		// HashedPassword:
	}

	if err := RespondWithJSON(w, http.StatusCreated, jsonuser); err != nil {
		log.Printf("Error encoding the user to json: %v", err)
		w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerChirpCreation(w http.ResponseWriter, req *http.Request) {
	chirpData, err := decodeRequestBody[struct {
		Body   string    `json:"body"`
		UserId uuid.UUID `json:"user_id"`
	}](req)
	if err != nil {
		log.Printf("Error decoding the user for creation: %v", err)
		w.WriteHeader(400)
		return
	}

	body := chirpData.Body
	userId := chirpData.UserId
	creationParams := database.CreateChirpParams{
		Body:   body,
		UserID: uuid.UUID(userId),
	}

	validparams, err := validateParams(creationParams)
	if err != nil {
		log.Printf("ValidateParamsError: %v", err)
		return
	}

	// Creation
	chirp, err := cfg.DBQueries.CreateChirp(req.Context(), validparams)
	if err != nil {
		w.WriteHeader(400)
		log.Printf("Error creating chirp in database: %v", err)
		return
	}

	// due to mapping of user struct to json keys
	// can also change the config of sqlc to generate json code with it
	jsonchirp := Chirp{
		ID:        uuid.UUID(chirp.ID),
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}

	if err := RespondWithJSON(w, http.StatusCreated, jsonchirp); err != nil {
		log.Printf("Error encoding the chirp to json: %v", err)
		w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerGetChirps(w http.ResponseWriter, req *http.Request) {
	// chirp struct will be used
	chirps, err := cfg.DBQueries.GetChirps(req.Context())
	if err != nil {
		log.Printf("Error getting chirps from database: %v", err)
		w.WriteHeader(400)
		return
	}

	var result []Chirp
	for _, chirp := range chirps {
		main_chirp := Chirp{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		}
		result = append(result, main_chirp)
	}
	if err := RespondWithJSON(w, http.StatusOK, result); err != nil {
		log.Printf("Error encoding the chirps to json: %v", err)
		w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerGetChirp(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("chirpID")
	chirpID, err := uuid.Parse(id)
	if err != nil {
		log.Printf("Error parsing the chirp id: %v", err)
		w.WriteHeader(400)
		return
	}

	chirp, err := cfg.DBQueries.GetChirp(req.Context(), chirpID)
	if err != nil {
		log.Printf("Error geting the chirp from database: %v", err)
		w.WriteHeader(404)
		return
	}

	mChirp := Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}

	if err := RespondWithJSON(w, http.StatusOK, mChirp); err != nil {
		log.Printf("Error encoding the chirp to json: %v", err)
		w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, req *http.Request) {
	bodyData, err := decodeRequestBody[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](req)
	if err != nil {
		log.Printf("Error decoding the request body: %v", err)
		w.WriteHeader(400)
		return
	}
	email := bodyData.Email
	pass := bodyData.Password

	// to get the hash of the user of the given email
	// get the user with email
	user, err := cfg.DBQueries.GetUserWithEmail(req.Context(), email)
	if err != nil {
		log.Printf("Error getting user from database with email: %v", err)
		w.WriteHeader(401)
		return
	}

	check, err := auth.CheckPasswordHash(pass, user.HashedPassword)
	if err != nil {
		log.Printf("Error checking the password: %v", err)
		w.WriteHeader(401)
		return
	}

	if check { // authorized
		// w.WriteHeader(200)
		if err := RespondWithJSON(w, 200, User{
			ID:        user.ID,
			CreatedAt: user.CreatedAt,
			UpdatedAt: user.UpdatedAt,
			Email:     user.Email,
		}); err != nil {
			log.Printf("Error marshalling the json: %v", err)
			w.WriteHeader(http.StatusNotAcceptable)
		}
	} else {
		w.WriteHeader(401)
		msg := []byte("Incorrect email or password")
		w.Write(msg)
	}
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Printf("Error opening the database connection: %v", err)
	}
	dbq := database.New(db)

	apiCfg := apiConfig{
		fileserverHits: atomic.Int32{},
		DBQueries:      dbq,
		PLATFORM:       os.Getenv("PLATFORM"),
	}
	mux := http.ServeMux{}
	mux.HandleFunc("POST /admin/reset", apiCfg.handlerReset)
	mux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics)
	mux.HandleFunc("GET /api/healthz", handlerReady)
	// mux.HandleFunc("POST /api/validate_chirp", handlerValidateChirp)
	mux.HandleFunc("POST /api/users", apiCfg.handlerUserCreation)
	mux.HandleFunc("POST /api/chirps", apiCfg.handlerChirpCreation)
	mux.HandleFunc("GET /api/chirps", apiCfg.handlerGetChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.handlerGetChirp)
	mux.HandleFunc("POST /api/login", apiCfg.handlerLogin)
	mux.Handle(
		"/app/",
		http.StripPrefix(
			"/app",
			apiCfg.middlewareMetricsInc(
				http.FileServer(
					http.Dir("."),
				),
			),
		),
	)
	server := http.Server{
		Handler: &mux,
		Addr:    ":8080",
	}

	server.ListenAndServe()
}

func handlerReady(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte("OK"))
}
