package endpoints

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"Maurits2906/Smulpad/api/methods"
)

// Defaults and limits for the query parameters.
const (
	defaultLimit   = 10
	maxLimit       = 50
	maxMaxDistance = 20000 // meters
)

// defaultMaxDistance is the default search radius per mode, in meters.
// Bikes and cars often need detours (one-way streets, railways), so they
// search further.
var defaultMaxDistance = map[methods.Mode]float64{
	methods.Foot: 2000,
	methods.Bike: 5000,
	methods.Car:  10000,
}

// searchResponse is the JSON body of a successful search.
type searchResponse struct {
	Count   int              `json:"count"`
	Results []methods.Result `json:"results"`
}

// searchHandler returns a handler that searches the nearest places of the
// given categories (nil means all). Every search endpoint is built on this.
// The route must contain {mode}, e.g. "GET /food/{mode}".
func searchHandler(g *methods.Graph, categories []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mode, err := methods.ParseMode(r.PathValue("mode"))
		if err != nil {
			methods.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		opts, err := parseSearchOptions(r.URL.Query(), mode)
		if err != nil {
			methods.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		opts.Categories = categories

		results, err := g.SearchNearest(opts)
		if errors.Is(err, methods.ErrNoRoadNearby) {
			methods.WriteError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if err != nil {
			methods.WriteError(w, http.StatusInternalServerError, "search failed")
			return
		}

		if results == nil {
			results = []methods.Result{} // send [] instead of null
		}
		for i := range results {
			results[i].Distance = math.Round(results[i].Distance) // whole meters
		}
		methods.WriteJSON(w, http.StatusOK, searchResponse{Count: len(results), Results: results})
	}
}

// parseSearchOptions reads lat, lon, limit and max_distance from the query
// string.
func parseSearchOptions(q url.Values, mode methods.Mode) (methods.SearchOptions, error) {
	opts := methods.SearchOptions{Mode: mode}
	var err error

	if opts.Lat, err = parseFloat(q, "lat", math.NaN(), -90, 90); err != nil {
		return opts, err
	}
	if opts.Lon, err = parseFloat(q, "lon", math.NaN(), -180, 180); err != nil {
		return opts, err
	}
	if opts.MaxDistance, err = parseFloat(q, "max_distance", defaultMaxDistance[mode], 1, maxMaxDistance); err != nil {
		return opts, err
	}

	limit, err := parseFloat(q, "limit", defaultLimit, 1, maxLimit)
	if err != nil {
		return opts, err
	}
	opts.Limit = int(limit)

	return opts, nil
}

// parseFloat reads a number from the query string and checks it lies
// between lo and hi. If the parameter is missing, def is used; a NaN def
// means the parameter is required.
func parseFloat(q url.Values, name string, def, lo, hi float64) (float64, error) {
	s := q.Get(name)
	if s == "" {
		if math.IsNaN(def) {
			return 0, fmt.Errorf("%s is required", name)
		}
		return def, nil
	}

	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < lo || v > hi {
		return 0, fmt.Errorf("%s must be a number between %g and %g", name, lo, hi)
	}
	return v, nil
}
