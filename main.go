package main

import (
	"crypto/rand"
	"encoding/json"
	"log"
	"math/big"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

var db *pgxpool.Pool

// CreateLinkRequest represents the request payload for creating a new link
type CreateLinkRequest struct {
	URL         string `json:"url"`
	CustomAlias string `json:"custom_alias"`
}

func main() {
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
	code, err := insertLink(req.URL, req.CustomAlias)
	if err != nil {
		http.Error(w, "failed to create link", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", code)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"code":      code,
		"short_url": "http://" + r.Host + "/" + code,
		"long_url":  req.URL,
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

	code, err := insertLink(req.URL, req.CustomAlias)
	if err != nil {
		http.Error(w, "failed to create link", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json") // body will be JSON
	w.Header().Set("Location", "/api/v1/links/"+code)  // where the new link can be fetched
	w.WriteHeader(http.StatusCreated)                  // 201: something was created
	json.NewEncoder(w).Encode(map[string]string{       // tell the client what was made
		"code":      code,
		"short_url": "http://" + r.Host + "/" + code,
		"long_url":  req.URL,
	})
}
