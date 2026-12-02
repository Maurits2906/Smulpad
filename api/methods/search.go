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

// visit is what a search knows about a node it has reached.
type visit struct {
	distance  float64 // shortest distance from the start found so far
	remaining float64 // estimate of the distance to the closest place
	done      bool    // handled, distance is final
}

// SearchNearest finds the places closest to a coordinate, measured over the
// road network, sorted from closest to furthest.
//
// It uses the A* algorithm: it visits nodes in order of the distance from the
// start plus an estimate of the distance still to go. The estimate is the
// straight line to the closest place of the right category. A road is never
// shorter than that, so the estimate is never too high and the results are
// exact, while roads that lead away from all places are left out.
func (g *Graph) SearchNearest(opts SearchOptions) ([]Result, error) {
	if opts.Limit <= 0 || opts.MaxDistance <= 0 {
		return nil, nil
	}

	starts := g.nearest(opts.Lat, opts.Lon, opts.Mode, startCandidates)
	if len(starts) == 0 {
		return nil, ErrNoRoadNearby
	}

	placesAt := g.placesAt[opts.Mode]
	var results []Result // always sorted, at most opts.Limit long

	// useful reports whether a place at this distance belongs in the results.
	useful := func(distance float64) bool {
		return distance <= opts.MaxDistance &&
			(len(results) < opts.Limit || distance < results[len(results)-1].Distance)
	}

	visits := make(map[int32]visit)
	queue := &nodeQueue{}

	// reach stores a way to get to a node, if it is the shortest so far.
	reach := func(node int32, distance float64) {
		v, seen := visits[node]
		if seen && (v.done || distance >= v.distance) {
			return
		}
		if !seen {
			v.remaining = g.distanceToPlace(node, opts.Categories)
		}
		v.distance = distance
		visits[node] = v
		// No place can be reached through this node for less than total.
		if total := distance + v.remaining; useful(total) {
			heap.Push(queue, queueItem{node, total})
		}
	}

	for _, s := range starts {
		if s.distance > starts[0].distance+startSlackMeters {
			break
		}
		reach(s.node, s.distance)
	}

	for queue.Len() > 0 {
		item := heap.Pop(queue).(queueItem)
		// Every node still to come has at least this total, so stop when that
		// is too far or cannot beat the results we already have.
		if !useful(item.total) {
			break
		}

		// The queue can hold old, longer entries for a node; skip those.
		u := item.node
		visited := visits[u]
		if visited.done {
			continue
		}
		visited.done = true
		visits[u] = visited
		d := visited.distance

		// Collect the places attached to this node.
		for _, sp := range placesAt[u] {
			p := g.Places[sp.place]
			total := d + sp.distance
			if !useful(total) {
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
			reach(v, d+Haversine(float64(g.lat[u]), float64(g.lon[u]), float64(g.lat[v]), float64(g.lon[v])))
		}
	}

	return results, nil
}

// distanceToPlace returns the straight-line distance in meters from a node to
// the closest place of the given categories (empty means all). This is the
// estimate A* uses.
func (g *Graph) distanceToPlace(node int32, categories []string) float64 {
	at := pointOf(float64(g.lat[node]), float64(g.lon[node]))
	if len(categories) == 0 {
		return squaredToMeters(g.placeTrees[""].nearest(at, 0, maxSquared))
	}
	best := maxSquared
	for _, category := range categories {
		best = g.placeTrees[category].nearest(at, 0, best)
	}
	return squaredToMeters(best)
}

// queueItem and nodeQueue form the priority queue for A*: the node with the
// smallest total always comes out first.
type queueItem struct {
	node  int32
	total float64 // distance from the start plus the estimate still to go
}

type nodeQueue []queueItem

func (q nodeQueue) Len() int           { return len(q) }
func (q nodeQueue) Less(i, j int) bool { return q[i].total < q[j].total }
func (q nodeQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *nodeQueue) Push(x any)        { *q = append(*q, x.(queueItem)) }
func (q *nodeQueue) Pop() any {
	old := *q
	item := old[len(old)-1]
	*q = old[:len(old)-1]
	return item
}
