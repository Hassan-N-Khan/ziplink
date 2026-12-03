package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	baseURL    = "http://localhost:8080"
	codeLength = 7
	base62     = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

type Link struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	ShortURL  string    `json:"short_url"`
	CreatedAt time.Time `json:"created_at"`
}

// In-memory storage; data is lost on restart.
var (
	mu    sync.Mutex
	links = map[string]Link{}
)

func main() {
	// Initialize the standard router
	mux := http.NewServeMux()

	// Create a short link
	mux.HandleFunc("POST /api/v1/links", createLink)

	// Start the server on port 8080
	fmt.Println("Server listening on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

// createLink handles POST /api/v1/links
func createLink(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB limit

	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	u, err := url.ParseRequestURI(req.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "url must be an absolute http(s) URL"})
		return
	}

	mu.Lock()
	code := newCode()
	for _, taken := links[code]; taken; _, taken = links[code] {
		code = newCode() // retry on the (very rare) collision
	}
	link := Link{
		Code:      code,
		URL:       req.URL,
		ShortURL:  baseURL + "/" + code,
		CreatedAt: time.Now().UTC(),
	}
	links[code] = link
	mu.Unlock()

	w.Header().Set("Location", "/api/v1/links/"+code)
	writeJSON(w, http.StatusCreated, link)
}

// newCode returns a random base62 string of length codeLength.
func newCode() string {
	b := make([]byte, codeLength)
	rand.Read(b)
	for i := range b {
		b[i] = base62[int(b[i])%len(base62)]
	}
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
