package data

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"Maurits2906/Smulpad/api/methods"
)

// refreshTimeout stops a refresh that hangs (e.g. a stalled download), so
// the next day's refresh still happens.
const refreshTimeout = 6 * time.Hour

// RefreshDaily fetches the OSM data again every day at the given time of day
// (only the hour and minute of at are used, in the local time zone) and then
// swaps the new graph in. Searches keep using the old graph until then. If a
// refresh fails, the old graph stays and it tries again the next day.
//
// It never returns, so run it in a goroutine.
func RefreshDaily(ctx context.Context, dir string, at time.Time, graph *atomic.Pointer[methods.Graph]) {
	for {
		next := nextRun(time.Now(), at)
		log.Println("next data refresh at", next.Format("2006-01-02 15:04 MST"))
		time.Sleep(time.Until(next))

		log.Println("refreshing OSM data...")
		g, err := refresh(ctx, dir)
		if err != nil {
			log.Printf("data refresh failed, keeping the old data: %v", err)
			continue
		}
		graph.Store(g)
		log.Printf("data refreshed, loaded %d places", len(g.Places))
	}
}

// refresh downloads the OSM data and builds a new graph from it.
func refresh(ctx context.Context, dir string) (*methods.Graph, error) {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()

	path, err := FetchOSMData(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("fetch OSM data: %w", err)
	}
	return LoadGraph(ctx, path)
}

// nextRun returns the first moment after now with the time of day of at.
func nextRun(now, at time.Time) time.Time {
	year, month, day := now.Date()
	next := time.Date(year, month, day, at.Hour(), at.Minute(), 0, 0, now.Location())
	if !next.After(now) {
		// Not Add(24h): days are 23 or 25 hours long when the clock changes.
		next = time.Date(year, month, day+1, at.Hour(), at.Minute(), 0, 0, now.Location())
	}
	return next
}
