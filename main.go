package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var db *pgxpool.Pool

// CreateLinkRequest represents the request payload for creating a new link
type CreateLinkRequest struct {
	URL         string `json:"url"`
	CustomAlias string `json:"custom_alias"`
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file loaded:", err)
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	ctx := context.Background()

	var err error
	db, err = pgxpool.New(ctx, dsn) // = and not :=, so the global db is set
	if err != nil {
		log.Fatalf("create pool: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		log.Fatalf("cannot reach database: %v", err)
	}

	log.Println("connected to postgres")
	mux := http.NewServeMux()
	mux.HandleFunc("POST /links", postLinkHandler)
	mux.HandleFunc("GET /links/{code}", getLinkHandler)
	mux.HandleFunc("GET /{code}", redirectHandler)

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func generateShortCode(length int) (string, error) {
	// Implement your short code generation logic here
	alphabet := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	b := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))

	for i := range b {
		n, err := rand.Int(rand.Reader, max) // uniform random number in [0, 62)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

func insertLink(url string, customAlias string) (string, error) {
	shortCode, err := generateShortCode(6)
	if err != nil {
		return "", err
	}
	return shortCode, nil
}

func normalizeURL(raw string) (longURL string, normalized string, err error) {
	longURL = strings.TrimSpace(raw)

	// Add https:// if there is no scheme. This must happen before parsing.
	// A "://" that comes after a / ? or # is part of the path, not the scheme.
	scheme, _, found := strings.Cut(longURL, "://")
	if !found || strings.ContainsAny(scheme, "/?#") {
		longURL = "https://" + longURL
	}

	u, err := url.Parse(longURL)
	if err != nil {
		return "", "", err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", "", errors.New("not a valid http or https link")
	}

	// Leaving out u.Scheme and u.Fragment is what makes http/https
	// and anything after # not matter.
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimSuffix(u.EscapedPath(), "/")

	normalized = host + path
	if u.RawQuery != "" {
		normalized += "?" + u.RawQuery
	}
	return longURL, normalized, nil
}

func checkLinkExists(normalized string) (bool, error) {
	var exists bool
	err := db.QueryRow(context.Background(),
		"SELECT EXISTS(SELECT 1 FROM links WHERE normalized_url = $1)",
		normalized,
	).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func postLinkHandler(w http.ResponseWriter, r *http.Request) {
	// Handle the request here
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // limit the body to 1 MB

	var req CreateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	longURL, normalized, err := normalizeURL(req.URL)
	if err != nil {
		http.Error(w, "url is not valid", http.StatusBadRequest)
		return
	}

	exists, err := checkLinkExists(normalized)
	if err != nil {
		http.Error(w, "failed to check link", http.StatusInternalServerError)
		return
	}
	if exists {
		http.Error(w, "link already exists", http.StatusConflict)
		return
	}

	code, err := insertLink(longURL, req.CustomAlias)
	if err != nil {
		http.Error(w, "failed to create link", http.StatusInternalServerError)
		return
	}

	_, err = db.Exec(r.Context(),
		"INSERT INTO links (code, long_url, normalized_url) VALUES ($1, $2, $3)",
		code, longURL, normalized,
	)
	if err != nil {
		log.Printf("insert link: %v", err)
		http.Error(w, "failed to save link", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", code)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"code":           code,
		"short_url":      "http://" + r.Host + "/" + code,
		"long_url":       longURL,
		"normalized_url": normalized,
	})

}

func getLinkHandler(w http.ResponseWriter, r *http.Request) {
	// Handle the request here
	var req CreateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(req)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	// Handle the request here
	var req CreateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json") // body will be JSON
	w.Header().Set("Location", req.URL)                // redirect
	w.WriteHeader(http.StatusFound)                    // 302 Found
}
