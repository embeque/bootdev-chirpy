package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"github.com/embeque/bootdev-chirpy/internal/auth"
	"github.com/embeque/bootdev-chirpy/internal/database"
	_ "github.com/lib/pq"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Email        string    `json:"email"`
	Token        string    `json:"token"`
	RefreshToken string    `json:"refresh_token"`
	IsChirpyRed  bool      `json:"is_chirpy_red"`
	// HashedPassword string `json:"password"`
}

func toJSONUser(user database.User) User {
	return User{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}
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
	SECRET         string
	PolkaKey       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, req)
	})
}

func (cfg *apiConfig) Validate(w http.ResponseWriter, req *http.Request) uuid.UUID {
	token, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Error get 'Authorization' header from the request: %v", err)
		w.WriteHeader(401)
		return uuid.UUID{}
	}
	userId, err := auth.ValidateJWT(token, cfg.SECRET)
	if err != nil {
		log.Printf("Error Authenticating the user: %v", err)
		w.WriteHeader(401)
		return uuid.UUID{}
	}

	return userId
}

// func (cfg *apiConfig) middlewareAuthenticate(next func(http.ResponseWriter, *http.Request)) func(http.ResponseWriter, *http.Request) {
// 	return func(w http.ResponseWriter, req *http.Request) {

// 		// if authenticated
// 		next(w, req)
// 	}
// }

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

	jsonuser := toJSONUser(user)

	if err := RespondWithJSON(w, http.StatusCreated, jsonuser); err != nil {
		log.Printf("Error encoding the user to json: %v", err)
		w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerChirpCreation(w http.ResponseWriter, req *http.Request) {
	chirpData, err := decodeRequestBody[struct {
		Body string `json:"body"`
		// UserId uuid.UUID `json:"user_id"`
	}](req)
	if err != nil {
		log.Printf("Error decoding the user for creation: %v", err)
		w.WriteHeader(400)
		return
	}

	body := chirpData.Body
	// userId := chirpData.UserId
	// fmt.Println(userId)

	// JWT Validation
	userId := cfg.Validate(w, req)
	if userId == uuid.Nil {
		log.Print("ValidationError")
		return
	}

	creationParams := database.CreateChirpParams{
		Body:   body,
		UserID: userId,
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
		// w.WriteHeader(400)
		return
	}
}

func (cfg *apiConfig) handlerGetChirps(w http.ResponseWriter, req *http.Request) {
	var result []Chirp
	var chirps []database.Chirp
	var err error
	var sorting string = "asc"

	id_value := req.URL.Query().Get("author_id")
	sort_value := req.URL.Query().Get("sort")
	if sort_value == "desc" {
		sorting = sort_value
	}

	if id_value != "" {
		author_id, err := uuid.Parse(id_value)
		if err != nil {
			w.WriteHeader(400)
			log.Printf("Error parsing the given authorid: %v", err)
			return
		}
		chirps, err = cfg.DBQueries.GetChirpsOfAuthor(req.Context(), author_id)
		if err != nil {
			w.WriteHeader(400)
			log.Printf("Error geting chirps of author from database: %v", err)
			return
		}

	} else {
		// chirp struct will be used
		chirps, err = cfg.DBQueries.GetChirps(req.Context())
		if err != nil {
			log.Printf("Error getting chirps from database: %v", err)
			w.WriteHeader(400)
			return
		}
	}

	// mapping to local json chirps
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

	//sorting
	fmt.Println(result)
	if sorting != "asc" {
		sort.Slice(result, func(i, j int) bool {
			return result[i].CreatedAt.After(result[j].CreatedAt)
		})
	}
	fmt.Println(result)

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

// func createRefreshToken(userid uuid.UUID){

// }

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, req *http.Request) {
	bodyData, err := decodeRequestBody[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		// Expiration int    `json:"expires_in_seconds"`
	}](req)

	if err != nil {
		log.Printf("Error decoding the request body: %v", err)
		w.WriteHeader(400)
		return
	}
	email := bodyData.Email
	pass := bodyData.Password
	exp := 3600
	// if exp > 3600 || exp == 0 {
	// 	exp = 3600
	// }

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
		w.WriteHeader(200)
		token, err := auth.MakeJWT(user.ID, cfg.SECRET, time.Duration(exp)*time.Second)
		if err != nil {
			log.Printf("Error making token from userid: %v", err)
			return
		}
		// create refresh token
		rttoken := auth.MakeRefreshToken()
		rtParams := database.CreateRefreshTokenParams{
			Token:     rttoken,
			UserID:    user.ID,
			ExpiresAt: time.Now().AddDate(0, 0, 60),
		}
		_, err = cfg.DBQueries.CreateRefreshToken(req.Context(), rtParams)
		if err != nil {
			log.Printf("Error creating refresh token db entry: %v", err)
			return
		}

		jsonuser := toJSONUser(user)
		jsonuser.Token = token
		jsonuser.RefreshToken = rttoken
		if err := RespondWithJSON(w, 200, jsonuser); err != nil {
			log.Printf("Error marshalling the json: %v", err)
			w.WriteHeader(http.StatusNotAcceptable)
		}
	} else {
		w.WriteHeader(401)
		msg := []byte("Incorrect email or password")
		w.Write(msg)
	}
}

func (cfg *apiConfig) handlerRefresh(w http.ResponseWriter, req *http.Request) {
	authHeader := req.Header.Get("Authorization")
	if authHeader == "" {
		log.Printf("No Refresh token in Headers")
		return
	}

	h_str := strings.Split(authHeader, " ")
	token := h_str[len(h_str)-1]

	refresh_token, err := cfg.DBQueries.GetRefreshToken(req.Context(), token)
	if err != nil {
		log.Printf("Error Getting refresh token from db: %v", err)
		return
	}

	if refresh_token.RevokedAt.Valid || refresh_token.ExpiresAt.Before(time.Now()) {
		w.WriteHeader(401)
		return
	}

	// w.WriteHeader(200)
	// user, err := cfg.DBQueries.GetUserFromRefreshToken(req.Context(), token)
	// if err != nil {
	// 	log.Printf("Error getting user from db using token: %v", err)
	// 	return
	// }
	new_access_token, err := auth.MakeJWT(refresh_token.UserID, cfg.SECRET, time.Hour)
	if err != nil {
		log.Printf("Error creating new token for user: %v", err)
		return
	}

	err = RespondWithJSON(w, 200, struct {
		Token string `json:"token"`
	}{
		Token: new_access_token,
	})
	if err != nil {
		log.Printf("Error responding with the json object :%v", err)
		return
	}
}

func (cfg *apiConfig) handlerRevoke(w http.ResponseWriter, req *http.Request) {
	token, err := auth.GetBearerToken(req.Header)
	if err != nil {
		log.Printf("Error geting bearertoken :%v", err)
		return
	}
	// authHeader := req.Header.Get("Authorization")
	// if authHeader == "" {
	// 	log.Printf("No Refresh token in Headers")
	// 	return
	// }

	// h_str := strings.Split(authHeader, " ")
	// token := h_str[len(h_str)-1]

	// deleteed commands
	// refresh_token, err := cfg.DBQueries.GetRefreshToken(req.Context(), token)
	// if err != nil {
	// 	log.Printf("Error Getting refresh token from db: %v", err)
	// 	return
	// }

	_, err = cfg.DBQueries.RevokeToken(req.Context(), token)
	if err != nil {
		log.Printf("Error revoking token: %v", err)
		return
	}

	w.WriteHeader(204)

	// if refresh_token.RevokedAt.Valid && refresh_token.ExpiresAt.Before(time.Now()) {
	// 	w.WriteHeader(401)
	// 	return
	// }

	// // w.WriteHeader(200)
	// // user, err := cfg.DBQueries.GetUserFromRefreshToken(req.Context(), token)
	// // if err != nil {
	// // 	log.Printf("Error getting user from db using token: %v", err)
	// // 	return
	// // }
	// new_access_token, err := auth.MakeJWT(refresh_token.UserID, cfg.SECRET, time.Hour)
	// if err != nil {
	// 	log.Printf("Error creating new token for user: %v", err)
	// 	return
	// }

	// err = RespondWithJSON(w, 200, struct {
	// 	Token string `json:"token"`
	// }{
	// 	Token: new_access_token,
	// })
	// if err != nil {
	// 	log.Printf("Error responding with the json object :%v", err)
	// 	return
	// }
}

func (cfg *apiConfig) handlerUpdateUser(w http.ResponseWriter, req *http.Request) {
	token, err := auth.GetBearerToken(req.Header)
	if err != nil {
		w.WriteHeader(401)
		log.Printf("Error geting bearer token: %v", err)
		return
	}

	// validate
	userid, err := auth.ValidateJWT(token, cfg.SECRET)
	if err != nil {
		w.WriteHeader(401)
		log.Printf("Error validating jwt: %v", err)
		return
	}

	body, err := decodeRequestBody[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](req)
	if err != nil {
		log.Printf("Error decoding body: %v", err)
		return
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		log.Printf("Error making hash of password: %v", err)
		return
	}

	updateParams := database.UpdateUserParams{
		ID:             userid,
		Email:          body.Email,
		HashedPassword: hash,
	}
	user, err := cfg.DBQueries.UpdateUser(req.Context(), updateParams)
	if err != nil {
		log.Printf("Error updating user: %v", err)
		return
	}

	// database.user -> database.User
	jsonUser := toJSONUser(user)
	jsonUser.Token = token
	rttoken, err := cfg.DBQueries.GetUserToken(req.Context(), userid)
	if err != nil {
		log.Printf("Error geting refresh token: %v", err)
		return
	}
	jsonUser.RefreshToken = rttoken

	RespondWithJSON(w, 200, jsonUser)
}

func (cfg *apiConfig) handlerDeleteChirp(w http.ResponseWriter, req *http.Request) {
	token, err := auth.GetBearerToken(req.Header)
	if err != nil {
		w.WriteHeader(401)
		log.Printf("Error getting bearertoken: %v", err)
		return
	}

	// validation
	userid, err := auth.ValidateJWT(token, cfg.SECRET)
	if err != nil {
		w.WriteHeader(403)
		log.Printf("Error validating jwt: %v", err)
		return
	}

	value := req.PathValue("chirpID")
	chirpid, err := uuid.Parse(value)
	if err != nil {
		w.WriteHeader(403)
		log.Printf("error parsing uuid of chirpid: %v", err)
		return
	}

	chirp, err := cfg.DBQueries.GetChirp(req.Context(), chirpid)
	if err != nil {
		w.WriteHeader(404)
		log.Printf("Error getting the chirp from db: %v", err)
		return
	}

	// creator of chirp
	if chirp.UserID != userid {
		w.WriteHeader(403)
		msg := "Cannot delete chirp created by another user"
		w.Write([]byte(msg))
		return
	}

	// delete chirp
	err = cfg.DBQueries.DeleteChirp(req.Context(), chirpid)
	if err != nil {
		log.Printf("Error deleting the chirp from db: %v", err)
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) handlerSubscribeRed(w http.ResponseWriter, req *http.Request) {
	api, err := auth.GetAPIKey(req.Header)
	if err != nil {
		w.WriteHeader(401)
		log.Printf("Error geting api key from headers: %v", err)
		return
	}

	if api != cfg.PolkaKey {
		w.WriteHeader(401)
		log.Printf("Polka api key don't match")
		return
	}

	body, err := decodeRequestBody[struct {
		Event string `json:"event"`
		Data  struct {
			UserID string `json:"user_id"`
		} `json:"data"`
	}](req)
	if err != nil {
		w.WriteHeader(400)
		log.Printf("Error decoding the request body:%v", err)
		return
	}

	if body.Event != "user.upgraded" {
		w.WriteHeader(204)
		log.Printf("Received other event: %s", body.Event)
		return
	}

	user_id, err := uuid.Parse(body.Data.UserID)
	if err != nil {
		w.WriteHeader(400)
		log.Printf("Error parsing userid: %v", err)
		return
	}

	err = cfg.DBQueries.UpgradeWithId(req.Context(), user_id)
	if err != nil {
		// see if this func can check if users don't exist
		w.WriteHeader(404)
		log.Printf("Error updating the user subscription: %v", err)
		return
	}

	// user subscription has been updated
	w.WriteHeader(204)
}

func main() {
	// authcheck()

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
		SECRET:         os.Getenv("SECRET"),
		PolkaKey:       os.Getenv("POLKA_KEY"),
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
	mux.HandleFunc("POST /api/refresh", apiCfg.handlerRefresh)
	mux.HandleFunc("POST /api/revoke", apiCfg.handlerRevoke)

	// authorization
	mux.HandleFunc("PUT /api/users", apiCfg.handlerUpdateUser)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.handlerDeleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.handlerSubscribeRed)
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

// func authcheck() {
// 	usid := uuid.New()
// 	bytes := make([]byte, 50)
// 	if _, err := rand.Read(bytes); err != nil {
// 		log.Print(err)
// 		return
// 	}

// 	secret := base64.URLEncoding.EncodeToString(bytes)

// 	fmt.Printf("created secret: %v\n", secret)

// 	token, err := auth.MakeJWT(usid, secret, time.Hour)
// 	if err != nil {
// 		log.Print(err)
// 		return
// 	}

// 	fmt.Println("token created")

// 	newusid, err := auth.ValidateJWT(token, secret)
// 	if err != nil {
// 		fmt.Print(err)
// 		return
// 	}
// 	fmt.Printf("user id retrieved: %v\nz", newusid)
// }
