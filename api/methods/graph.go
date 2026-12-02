package methods

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Mode is a way of travelling. Modes are bit flags, so a road that allows
// several modes stores them combined (e.g. Foot|Bike).
type Mode uint8

const (
	Foot Mode = 1 << iota
	Bike
	Car
)

var allModes = []Mode{Foot, Bike, Car}

func (m Mode) String() string {
	switch m {
	case Foot:
		return "foot"
	case Bike:
		return "bike"
	case Car:
		return "car"
	}
	return fmt.Sprintf("Mode(%d)", uint8(m))
}

// ParseMode turns "foot", "bike" or "car" into a Mode.
func ParseMode(s string) (Mode, error) {
	for _, m := range allModes {
		if m.String() == s {
			return m, nil
		}
	}
	return 0, fmt.Errorf("unknown mode %q (use foot, bike or car)", s)
}

const (
	earthRadiusMeters = 6371000.0

	// maxSnapMeters is how far a coordinate may be from the nearest usable
	// road node to still count as reachable.
	maxSnapMeters = 500

	// gridCellDegrees is the size of one cell of the spatial grid. In Belgium
	// that is roughly 550 m north-south and 350 m east-west.
	gridCellDegrees = 0.005

	// maxSnapRings is how many rings of grid cells nearest searches at most.
	// Belgium needs 2; 10 is enough up to 84 degrees north or south. Closer to
	// the poles the cells become so narrow that the search would never end.
	maxSnapRings = 10

	// minComponentSize is the smallest piece of connected road network a
	// mode may start from or attach places to. Smaller pieces (a parking lot
	// inside a pedestrian zone, a cut-off driveway) lead nowhere.
	minComponentSize = 200
)

// Haversine returns the straight-line distance in meters between two
// coordinates on the earth's surface.
func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const toRad = math.Pi / 180

	dLat := (lat2 - lat1) * toRad
	dLon := (lon2 - lon1) * toRad

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLon/2)*math.Sin(dLon/2)

	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(a))
}

// Place is a place to eat (restaurant, cafe, bakery, ...).
type Place struct {
	ID           string  `json:"id"`                // OSM id, e.g. "node/123" or "way/456"
	Name         string  `json:"name"`              // may be empty
	Category     string  `json:"category"`          // OSM amenity/shop value, e.g. "restaurant"
	Address      string  `json:"address,omitempty"` // e.g. "Grote Markt 1, 1000 Brussel"
	Cuisine      string  `json:"cuisine,omitempty"`
	OpeningHours string  `json:"opening_hours,omitempty"`
	Website      string  `json:"website,omitempty"`
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
}

// Graph is the road network plus the places to eat attached to it.
//
// Nodes are numbered 0..n-1. The roads leaving node u are stored in
// targets[offsets[u]:offsets[u+1]] (a "compressed sparse row" layout, which
// uses far less memory than a map or a slice per node).
type Graph struct {
	lat, lon  []float32
	nodeModes []Mode // which modes can use each node

	offsets   []int32
	targets   []int32
	edgeModes []Mode // which modes may use each directed edge

	// grid puts every usable node in a square cell, so nearby nodes can be
	// found without checking all of them.
	grid map[int64][]int32

	Places []Place

	// placesAt[mode][node] are the places attached to that node for that mode.
	placesAt map[Mode]map[int32][]snappedPlace

	// placeTrees[category] holds the locations of the places of a category,
	// and placeTrees[""] those of all places.
	placeTrees map[string]placeTree
}

// snappedPlace is a place attached to a road node.
type snappedPlace struct {
	place    int32   // index in Graph.Places
	distance float64 // meters from the place to the node
}

// nearbyNode is a node found near a coordinate.
type nearbyNode struct {
	node     int32
	distance float64 // meters
}

// GraphBuilder collects nodes, roads and places, and turns them into a Graph.
// The zero value is ready to use.
type GraphBuilder struct {
	lat, lon []float32
	segments []segment
	places   []Place
}

// segment is a piece of road between two nodes, used while building.
type segment struct {
	from, to          int32
	forward, backward Mode // modes allowed from -> to, and to -> from
}

// AddNode adds a node and returns its number.
func (b *GraphBuilder) AddNode(lat, lon float64) int32 {
	b.lat = append(b.lat, float32(lat))
	b.lon = append(b.lon, float32(lon))
	return int32(len(b.lat) - 1)
}

// NodeCoords returns the coordinates of an added node.
func (b *GraphBuilder) NodeCoords(n int32) (lat, lon float64) {
	return float64(b.lat[n]), float64(b.lon[n])
}

// AddRoad adds a road between two nodes. forward are the modes allowed from
// -> to, backward those to -> from.
func (b *GraphBuilder) AddRoad(from, to int32, forward, backward Mode) {
	if from == to || (forward == 0 && backward == 0) {
		return
	}
	b.segments = append(b.segments, segment{from, to, forward, backward})
}

// AddPlace adds a place to eat.
func (b *GraphBuilder) AddPlace(p Place) {
	b.places = append(b.places, p)
}

// Build creates the Graph. The builder must not be used afterwards.
func (b *GraphBuilder) Build() *Graph {
	n := len(b.lat)
	g := &Graph{
		lat:       b.lat,
		lon:       b.lon,
		nodeModes: make([]Mode, n),
		offsets:   make([]int32, n+1),
		grid:      make(map[int64][]int32),
		Places:    b.places,
	}

	// Step 1: count the edges leaving each node.
	for _, s := range b.segments {
		if s.forward != 0 {
			g.offsets[s.from+1]++
		}
		if s.backward != 0 {
			g.offsets[s.to+1]++
		}
	}
	// Step 2: running total, so offsets[u] is where node u's edges start.
	for i := 1; i <= n; i++ {
		g.offsets[i] += g.offsets[i-1]
	}

	// Step 3: fill in the edges.
	g.targets = make([]int32, g.offsets[n])
	g.edgeModes = make([]Mode, g.offsets[n])
	next := slices.Clone(g.offsets[:n])

	addEdge := func(from, to int32, modes Mode) {
		g.targets[next[from]] = to
		g.edgeModes[next[from]] = modes
		next[from]++
		g.nodeModes[from] |= modes
		g.nodeModes[to] |= modes
	}
	for _, s := range b.segments {
		if s.forward != 0 {
			addEdge(s.from, s.to, s.forward)
		}
		if s.backward != 0 {
			addEdge(s.to, s.from, s.backward)
		}
	}
	b.segments = nil // free memory

	// Step 4: don't let modes use small pieces of road that lead nowhere.
	g.removeSmallComponents()

	// Step 5: put every usable node in the grid.
	for i := range g.lat {
		if g.nodeModes[i] != 0 {
			key := cellKey(cellOf(float64(g.lat[i]), float64(g.lon[i])))
			g.grid[key] = append(g.grid[key], int32(i))
		}
	}

	// Step 6: attach every place to its nearest road node, per mode.
	g.placesAt = make(map[Mode]map[int32][]snappedPlace)
	for _, mode := range allModes {
		atNode := make(map[int32][]snappedPlace)
		for i, p := range g.Places {
			if near := g.nearest(p.Lat, p.Lon, mode, 1); len(near) > 0 {
				atNode[near[0].node] = append(atNode[near[0].node], snappedPlace{int32(i), near[0].distance})
			}
		}
		g.placesAt[mode] = atNode
	}

	// Step 7: make the trees that tell a search how far the closest place is.
	points := make(map[string][]point)
	for _, p := range g.Places {
		at := pointOf(p.Lat, p.Lon)
		points[""] = append(points[""], at)
		points[p.Category] = append(points[p.Category], at)
	}
	g.placeTrees = make(map[string]placeTree)
	for category, pts := range points {
		g.placeTrees[category] = newPlaceTree(pts)
	}

	return g
}

// removeSmallComponents finds, per mode, which nodes are connected to each
// other, and takes the mode away from nodes in pieces smaller than
// minComponentSize. Searches then never start on, and places are never
// attached to, a piece of road that is cut off from the rest.
//
// It uses union-find: every node starts as its own group, and every road
// merges the groups of its two ends.
func (g *Graph) removeSmallComponents() {
	n := len(g.lat)
	parent := make([]int32, n) // parent[x] == x means x is the root of its group
	size := make([]int32, n)   // size of the group, only valid for roots

	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]] // shortcut, keeps the trees flat
			x = parent[x]
		}
		return x
	}

	for _, mode := range allModes {
		for i := range parent {
			parent[i] = int32(i)
			size[i] = 1
		}

		for u := range int32(n) {
			for e := g.offsets[u]; e < g.offsets[u+1]; e++ {
				if g.edgeModes[e]&mode == 0 {
					continue
				}
				a, b := find(u), find(g.targets[e])
				if a == b {
					continue
				}
				if size[a] < size[b] {
					a, b = b, a
				}
				parent[b] = a // hang the smaller group under the bigger one
				size[a] += size[b]
			}
		}

		for i := range int32(n) {
			if g.nodeModes[i]&mode != 0 && size[find(i)] < minComponentSize {
				g.nodeModes[i] &^= mode
			}
		}
	}
}

// nearest returns up to k nodes usable by mode within maxSnapMeters of the
// coordinate, closest first.
//
// It searches the grid cell of the coordinate first and then rings of cells
// around it, and stops as soon as no further ring can hold anything closer.
func (g *Graph) nearest(lat, lon float64, mode Mode, k int) []nearbyNode {
	// Smallest side of a cell in meters (east-west, which shrinks with latitude).
	cellMeters := gridCellDegrees * (math.Pi / 180) * earthRadiusMeters * math.Cos(lat*math.Pi/180)

	cx, cy := cellOf(lat, lon)
	var best []nearbyNode // the k closest so far, sorted

	for ring := int32(0); ring <= maxSnapRings; ring++ {
		for x := cx - ring; x <= cx+ring; x++ {
			for y := cy - ring; y <= cy+ring; y++ {
				// Only the border of the ring; the inside was done in earlier rings.
				if x != cx-ring && x != cx+ring && y != cy-ring && y != cy+ring {
					continue
				}
				for _, n := range g.grid[cellKey(x, y)] {
					if g.nodeModes[n]&mode == 0 {
						continue
					}
					d := Haversine(lat, lon, float64(g.lat[n]), float64(g.lon[n]))
					if d > maxSnapMeters || (len(best) == k && d >= best[k-1].distance) {
						continue
					}
					best = append(best, nearbyNode{n, d})
					slices.SortFunc(best, func(a, b nearbyNode) int { return cmp.Compare(a.distance, b.distance) })
					best = best[:min(len(best), k)]
				}
			}
		}

		// Every node in a later ring is at least this far away.
		minNextDistance := float64(ring) * cellMeters
		if minNextDistance > maxSnapMeters || (len(best) == k && best[k-1].distance <= minNextDistance) {
			break
		}
	}
	return best
}

func cellOf(lat, lon float64) (x, y int32) {
	return int32(math.Floor(lon / gridCellDegrees)), int32(math.Floor(lat / gridCellDegrees))
}

func cellKey(x, y int32) int64 {
	return int64(x)<<32 | int64(uint32(y))
}
