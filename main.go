package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata" // the Docker image has no time zone data, needed for TZ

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

	// Check this first, so a typo shows up before the long download.
	refreshAt, refreshDaily := envTimeOfDay("DATA_REFRESH_TIME")
	trustedProxies := envPrefixes("TRUSTED_PROXIES")

	// Fetch the OSM data only if we don't have it yet (takes ~25 minutes).
	path := filepath.Join(dataDir, data.FilteredFileName)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		log.Println("no OSM data found, downloading...")
		if path, err = data.FetchOSMData(ctx, dataDir); err != nil {
			log.Fatal(err)
		}
	}

	log.Println("loading", path)
	loaded, err := data.LoadGraph(ctx, path)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("loaded %d places", len(loaded.Places))

	// The graph is swapped for a new one by the daily refresh, while searches
	// are running.
	var graph atomic.Pointer[methods.Graph]
	graph.Store(loaded)
	loaded = nil // don't keep the first graph in memory after a refresh
	if refreshDaily {
		go data.RefreshDaily(ctx, dataDir, refreshAt, &graph)
	}

	// Limit searches per IP address. Pages, images and docs stay unlimited.
	limiter := methods.NewRateLimiter(
		envInt("RATE_LIMIT_PER_MINUTE", 60),
		envInt("RATE_LIMIT_BURST", 10),
		time.Duration(envInt("RATE_LIMIT_BLOCK_MINUTES", 5))*time.Minute,
		trustedProxies,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", endpoints.Home)
	mux.Handle("GET /static/", endpoints.Static)
	mux.Handle("GET /food/{mode}", limiter.Middleware(endpoints.Food(graph.Load)))
	mux.HandleFunc("GET /docs", endpoints.Docs)
	mux.HandleFunc("GET /docs/openapi.yaml", endpoints.OpenAPISpec(openAPISpec))

	addr := ":" + envOr("PORT", "8080")
	log.Println("listening on", addr)
	// The timeouts stop slow clients from keeping connections open forever.
	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Fatal(server.ListenAndServe())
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

// envTimeOfDay returns the environment variable key as a time of day (HH:MM),
// or false if it is not set.
func envTimeOfDay(key string) (time.Time, bool) {
	v := os.Getenv(key)
	if v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("15:04", v)
	if err != nil {
		log.Fatalf("%s must be a time like 04:00, got %q", key, v)
	}
	return t, true
}

// envPrefixes returns the environment variable key as a list of networks or
// IP addresses, separated by commas (e.g. "172.16.0.0/12, 10.0.0.5").
func envPrefixes(key string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, s := range strings.Split(os.Getenv(key), ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if ip, err := netip.ParseAddr(s); err == nil {
			prefixes = append(prefixes, netip.PrefixFrom(ip, ip.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(s)
		if err != nil {
			log.Fatalf("%s must be a list like 172.16.0.0/12,10.0.0.5, got %q", key, s)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes
}
