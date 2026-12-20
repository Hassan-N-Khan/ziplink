package main

import (
	"encoding/json"
	"log"
	"net/http"
)

// CreateLinkRequest represents the request payload for creating a new link
type CreateLinkRequest struct {
	URL         string `json:"url"`
	CustomAlias string `json:"custom_alias"`
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /links/{code}", postLinkHandler)
	mux.HandleFunc("GET /links/{code}", getLinkHandler)

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(req)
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
