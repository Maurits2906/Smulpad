package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"Maurits2906/Smulpad/api/data"
	"Maurits2906/Smulpad/api/endpoints"
	"Maurits2906/Smulpad/api/methods"
)

const dataDir = "data"

// openAPISpec is docs/openapi.yaml, built into the program.
//
//go:embed docs/openapi.yaml
var openAPISpec []byte

func main() {
	ctx := context.Background()

	// Fetch the OSM data only if we don't have it yet (takes ~25 minutes).
	path := filepath.Join(dataDir, data.FilteredFileName)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		log.Println("no OSM data found, downloading...")
		if path, err = data.FetchOSMData(ctx, dataDir); err != nil {
			log.Fatal(err)
		}
	}

	log.Println("loading", path)
	graph, err := data.LoadGraph(ctx, path)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("loaded %d places", len(graph.Places))

	// Limit searches per IP address. Pages, images and docs stay unlimited.
	limiter := methods.NewRateLimiter(
		envInt("RATE_LIMIT_PER_MINUTE", 60),
		envInt("RATE_LIMIT_BURST", 10),
		time.Duration(envInt("RATE_LIMIT_BLOCK_MINUTES", 5))*time.Minute,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", endpoints.Home)
	mux.Handle("GET /static/", endpoints.Static)
	mux.Handle("GET /food/{mode}", limiter.Middleware(endpoints.Food(graph)))
	mux.HandleFunc("GET /docs", endpoints.Docs)
	mux.HandleFunc("GET /docs/openapi.yaml", endpoints.OpenAPISpec(openAPISpec))

	addr := ":" + envOr("PORT", "8080")
	log.Println("listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// envOr returns the environment variable key, or def if it is not set.
func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// envInt returns the environment variable key as a positive whole number,
// or def if it is not set.
func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		log.Fatalf("%s must be a positive whole number, got %q", key, v)
	}
	return n
}
