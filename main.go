package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9023"
	}
	dataFile := os.Getenv("FOOTPRINT_FILE")
	if dataFile == "" {
		dataFile = "footprint.json"
	}
	ensureDir(dataFile)

	store, err := NewStore(dataFile)
	if err != nil {
		log.Fatalf("cannot open footprint data: %v", err)
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      buildMux(store, os.Getenv("API_KEY")),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("digital-footprint-tracker-api listening on port %s", port)
	log.Fatal(server.ListenAndServe())
}

// buildMux wires every route to the store. Tests use this same
// function, so the tests run the real server routes.
func buildMux(store *Store, apiKey string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/records", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, store.Records(r.URL.Query().Get("q"), r.URL.Query().Get("category"), r.URL.Query().Get("risk")))
		case http.MethodPost:
			if !checkKey(w, r, apiKey) {
				return
			}
			var rec Record
			if !readBody(w, r, &rec) {
				return
			}
			created, err := store.CreateRecord(rec)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/records/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/records/")
		parts := strings.Split(rest, "/")
		id := parts[0]
		if len(parts) == 2 && parts[1] == "exposures" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := store.Record(id); !ok {
					writeError(w, http.StatusNotFound, "record not found")
					return
				}
				writeJSON(w, http.StatusOK, store.Exposures(id))
			case http.MethodPost:
				if !checkKey(w, r, apiKey) {
					return
				}
				var exp Exposure
				if !readBody(w, r, &exp) {
					return
				}
				created, err := store.AddExposure(id, exp)
				if err != nil {
					if errors.Is(err, errNotFound) {
						writeError(w, http.StatusNotFound, "record not found")
						return
					}
					writeError(w, http.StatusBadRequest, err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, created)
			default:
				writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			}
			return
		}
		if len(parts) != 1 || id == "" {
			writeError(w, http.StatusNotFound, "record not found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			rec, ok := store.Record(id)
			if !ok {
				writeError(w, http.StatusNotFound, "record not found")
				return
			}
			writeJSON(w, http.StatusOK, rec)
		case http.MethodPut:
			if !checkKey(w, r, apiKey) {
				return
			}
			var rec Record
			if !readBody(w, r, &rec) {
				return
			}
			updated, err := store.UpdateRecord(id, rec)
			if err != nil {
				if errors.Is(err, errNotFound) {
					writeError(w, http.StatusNotFound, "record not found")
					return
				}
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			if !checkKey(w, r, apiKey) {
				return
			}
			if err := store.DeleteRecord(id); err != nil {
				writeError(w, http.StatusNotFound, "record not found")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/exposures", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, store.AllExposures())
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, store.Report())
	})
	return mux
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// checkKey guards the write endpoints. When no API_KEY is set, the
// API is open; when one is set, writes need the X-API-Key header.
func checkKey(w http.ResponseWriter, r *http.Request, apiKey string) bool {
	if apiKey == "" {
		return true
	}
	if r.Header.Get("X-API-Key") != apiKey {
		writeError(w, http.StatusUnauthorized, "a valid API key is required")
		return false
	}
	return true
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad JSON in request body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
