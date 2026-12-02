package methods

import (
	"cmp"
	"math"
	"slices"
)

// point is a place on a globe with radius 1. Straight lines between such
// points have no trouble with longitudes getting narrower near the poles.
type point [3]float64

func pointOf(lat, lon float64) point {
	sinLat, cosLat := math.Sincos(lat * math.Pi / 180)
	sinLon, cosLon := math.Sincos(lon * math.Pi / 180)
	return point{cosLat * cosLon, cosLat * sinLon, sinLat}
}

// maxSquared is the largest squared straight line between two points: right
// through the globe.
const maxSquared = 4.0

// squaredToMeters turns a squared straight line between two points into
// meters over the earth's surface.
func squaredToMeters(squared float64) float64 {
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(min(squared, maxSquared))/2)
}

// placeTree is a k-d tree: it finds the distance to the closest place without
// checking all of them. The middle point splits the others in two halves
// along one axis, and each half is again a tree that uses the next axis.
type placeTree []point

// newPlaceTree reorders points into a tree.
func newPlaceTree(points []point) placeTree {
	sortTree(points, 0)
	return points
}

func sortTree(points []point, axis int) {
	if len(points) < 2 {
		return
	}
	slices.SortFunc(points, func(a, b point) int { return cmp.Compare(a[axis], b[axis]) })
	mid := len(points) / 2
	sortTree(points[:mid], (axis+1)%3)
	sortTree(points[mid+1:], (axis+1)%3)
}

// nearest returns the squared distance from p to the closest point in the
// tree, or best if nothing is closer than that. Call it with axis 0.
func (t placeTree) nearest(p point, axis int, best float64) float64 {
	if len(t) == 0 {
		return best
	}
	mid := len(t) / 2
	dx, dy, dz := p[0]-t[mid][0], p[1]-t[mid][1], p[2]-t[mid][2]
	best = min(best, dx*dx+dy*dy+dz*dz)

	// First the half p lies in; the other only if it can hold something closer.
	toSplit := p[axis] - t[mid][axis]
	near, far := t[:mid], t[mid+1:]
	if toSplit > 0 {
		near, far = far, near
	}
	next := (axis + 1) % 3
	best = near.nearest(p, next, best)
	if toSplit*toSplit < best {
		best = far.nearest(p, next, best)
	}
	return best
}
