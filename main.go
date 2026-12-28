package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var db *pgxpool.Pool

var ErrCodeTaken = errors.New("code already taken")

type CreateLinkRequest struct {
	URL         string `json:"url"`
	CustomAlias string `json:"custom_alias"`
}

func main() {
	ctx := context.Background()

	// Load variables from .env into the environment (real env vars take precedence).
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("load .env: %v", err)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set (add it to .env)")
	}

	// Connect to Postgres. Use = (not :=) so the GLOBAL db is set.
	var err error
	db, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("create pool: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		log.Fatalf("cannot reach database: %v", err)
	}
	log.Println("connected to postgres")

	mux := http.NewServeMux()
	mux.HandleFunc("POST /links", postLinkHandler)      // create
	mux.HandleFunc("GET /links/{code}", getLinkHandler) // details
	mux.HandleFunc("GET /{code}", redirectHandler)      // redirect

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func generateShortCode(length int) (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

func tryInsert(ctx context.Context, code, longURL string) error {
	_, err := db.Exec(ctx,
		"INSERT INTO links (code, long_url) VALUES ($1, $2)",
		code, longURL,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique violation
		return ErrCodeTaken
	}
	return err
}

// insertLink uses the custom alias if one is given, otherwise a random code (retrying on collision).
func insertLink(ctx context.Context, longURL, customAlias string) (string, error) {
	if customAlias != "" {
		return customAlias, tryInsert(ctx, customAlias, longURL)
	}

	for i := 0; i < 5; i++ {
		code, err := generateShortCode(7)
		if err != nil {
			return "", err
		}
		err = tryInsert(ctx, code, longURL)
		if errors.Is(err, ErrCodeTaken) {
			continue // collision, try another code
		}
		return code, err
	}
	return "", errors.New("could not generate a unique code")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func postLinkHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req CreateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	code, err := insertLink(r.Context(), req.URL, req.CustomAlias)
	if errors.Is(err, ErrCodeTaken) {
		http.Error(w, "custom alias already taken", http.StatusConflict)
		return
	}
	if err != nil {
		log.Printf("insert link: %v", err)
		http.Error(w, "failed to create link", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Location", "/links/"+code)
	writeJSON(w, http.StatusCreated, map[string]string{
		"code":      code,
		"short_url": "http://" + r.Host + "/" + code,
		"long_url":  req.URL,
	})
}

func getLinkHandler(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	var longURL string
	err := db.QueryRow(r.Context(),
		"SELECT long_url FROM links WHERE code = $1", code,
	).Scan(&longURL)

	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "link not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("get link: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"code":      code,
		"short_url": "http://" + r.Host + "/" + code,
		"long_url":  longURL,
	})
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	var longURL string
	err := db.QueryRow(r.Context(),
		"SELECT long_url FROM links WHERE code = $1", code,
	).Scan(&longURL)

	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("redirect: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, longURL, http.StatusFound)
}
