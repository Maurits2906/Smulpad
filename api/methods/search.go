package methods

import (
	"cmp"
	"container/heap"
	"errors"
	"slices"
)

const (
	// startCandidates is how many nearby road nodes the search may start from.
	// Starting from several nodes avoids getting stuck when the very nearest
	// node lies on a small piece of road that connects to nothing.
	startCandidates = 5

	// startSlackMeters limits those start nodes to ones barely further than
	// the nearest. Otherwise the search could jump straight across a river
	// or against a one-way street.
	startSlackMeters = 25
)

// SearchOptions describes one search.
type SearchOptions struct {
	Lat, Lon    float64
	Mode        Mode
	MaxDistance float64  // meters over the road
	Limit       int      // maximum number of results
	Categories  []string // only these categories; empty means all
}

// Result is a place found by a search.
type Result struct {
	Place    Place   `json:"place"`
	Distance float64 `json:"distance"` // meters over the road
}

// ErrNoRoadNearby is returned when there is no road for the chosen mode
// close to the start coordinate.
var ErrNoRoadNearby = errors.New("no road nearby for this mode")

// SearchNearest finds the places closest to a coordinate, measured over the
// road network, sorted from closest to furthest.
//
// It uses Dijkstra's algorithm: starting at the coordinate it visits roads in
// order of increasing distance, and collects the places attached to every
// node it reaches.
func (g *Graph) SearchNearest(opts SearchOptions) ([]Result, error) {
	if opts.Limit <= 0 || opts.MaxDistance <= 0 {
		return nil, nil
	}

	starts := g.nearest(opts.Lat, opts.Lon, opts.Mode, startCandidates)
	if len(starts) == 0 {
		return nil, ErrNoRoadNearby
	}

	// dist holds the shortest distance found so far to every reached node.
	dist := make(map[int32]float64)
	queue := &nodeQueue{}
	for _, s := range starts {
		if s.distance > starts[0].distance+startSlackMeters {
			break
		}
		dist[s.node] = s.distance
		heap.Push(queue, queueItem{s.node, s.distance})
	}

	placesAt := g.placesAt[opts.Mode]
	var results []Result // always sorted, at most opts.Limit long
	full := func() bool { return len(results) == opts.Limit }

	for queue.Len() > 0 {
		item := heap.Pop(queue).(queueItem)
		u, d := item.node, item.distance

		// The queue can hold old, longer entries for a node; skip those.
		if d > dist[u] {
			continue
		}
		// Every node still to come is at least d away, so stop when that is
		// too far or cannot beat the results we already have.
		if d > opts.MaxDistance || (full() && d >= results[len(results)-1].Distance) {
			break
		}

		// Collect the places attached to this node.
		for _, sp := range placesAt[u] {
			p := g.Places[sp.place]
			total := d + sp.distance
			if total > opts.MaxDistance || (full() && total >= results[len(results)-1].Distance) {
				continue
			}
			if len(opts.Categories) > 0 && !slices.Contains(opts.Categories, p.Category) {
				continue
			}
			results = append(results, Result{p, total})
			slices.SortStableFunc(results, func(a, b Result) int { return cmp.Compare(a.Distance, b.Distance) })
			results = results[:min(len(results), opts.Limit)]
		}

		// Walk to the neighbours of u.
		for e := g.offsets[u]; e < g.offsets[u+1]; e++ {
			if g.edgeModes[e]&opts.Mode == 0 {
				continue
			}
			v := g.targets[e]
			nd := d + Haversine(float64(g.lat[u]), float64(g.lon[u]), float64(g.lat[v]), float64(g.lon[v]))
			if old, seen := dist[v]; !seen || nd < old {
				dist[v] = nd
				heap.Push(queue, queueItem{v, nd})
			}
		}
	}

	return results, nil
}

// queueItem and nodeQueue form the priority queue for Dijkstra: the node
// with the smallest distance always comes out first.
type queueItem struct {
	node     int32
	distance float64
}

type nodeQueue []queueItem

func (q nodeQueue) Len() int           { return len(q) }
func (q nodeQueue) Less(i, j int) bool { return q[i].distance < q[j].distance }
func (q nodeQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *nodeQueue) Push(x any)        { *q = append(*q, x.(queueItem)) }
func (q *nodeQueue) Pop() any {
	old := *q
	item := old[len(old)-1]
	*q = old[:len(old)-1]
	return item
}
