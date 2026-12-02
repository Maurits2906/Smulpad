package data

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"

	"Maurits2906/Smulpad/api/methods"
)

// Places to eat (OSM "amenity" and "shop" values).
var (
	foodAmenities = []string{"restaurant", "fast_food", "cafe", "bar", "pub", "food_court", "ice_cream"}
	foodShops     = []string{"bakery", "deli"}
)

// Road types (OSM "highway" values) each mode may use by default.
// Tags like foot=no or bicycle=yes on a road override these defaults.
var (
	commonRoads = []string{
		"primary", "primary_link", "secondary", "secondary_link", "tertiary", "tertiary_link",
		"unclassified", "residential", "living_street", "service", "road",
	}
	footRoads = slices.Concat(commonRoads, []string{
		"pedestrian", "footway", "path", "steps", "track", "cycleway", "bridleway", "corridor",
	})
	bikeRoads = slices.Concat(commonRoads, []string{"cycleway", "path", "track"})
	carRoads  = slices.Concat(commonRoads, []string{"motorway", "motorway_link", "trunk", "trunk_link"})

	// routableHighways are all road types at least one mode may use.
	routableHighways = slices.Compact(slices.Sorted(slices.Values(slices.Concat(footRoads, bikeRoads, carRoads))))
)

// LoadGraph reads a filtered .osm.pbf file (made by FetchOSMData) and builds
// the road network with all places to eat attached.
//
// The file must be sorted with all nodes before the ways, which is how
// Geofabrik and osmium write it.
func LoadGraph(ctx context.Context, path string) (*methods.Graph, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	scanner := osmpbf.New(ctx, f, runtime.GOMAXPROCS(-1))
	defer scanner.Close()
	scanner.SkipRelations = true

	var builder methods.GraphBuilder

	// nodeIDs[i] is the OSM id of builder node i. OSM ids come in ascending
	// order, so we can look them up with a binary search instead of a map,
	// which saves a lot of memory.
	var nodeIDs []osm.NodeID
	var wayNodes []int32

	for scanner.Scan() {
		switch obj := scanner.Object().(type) {
		case *osm.Node:
			if n := len(nodeIDs); n > 0 && obj.ID <= nodeIDs[n-1] {
				return nil, fmt.Errorf("%s is not sorted by node id", path)
			}
			nodeIDs = append(nodeIDs, obj.ID)
			builder.AddNode(obj.Lat, obj.Lon)

			if category, ok := foodCategory(obj.Tags); ok {
				builder.AddPlace(newPlace(obj.FeatureID().String(), category, obj.Tags, obj.Lat, obj.Lon))
			}

		case *osm.Way:
			wayNodes = wayNodes[:0]
			for _, wn := range obj.Nodes {
				if i, found := slices.BinarySearch(nodeIDs, wn.ID); found {
					wayNodes = append(wayNodes, int32(i))
				}
			}
			if len(wayNodes) == 0 {
				continue
			}

			forward, backward := roadAccess(obj.Tags)
			for i := 1; i < len(wayNodes); i++ {
				builder.AddRoad(wayNodes[i-1], wayNodes[i], forward, backward)
			}

			if category, ok := foodCategory(obj.Tags); ok {
				lat, lon := centre(&builder, wayNodes)
				builder.AddPlace(newPlace(obj.FeatureID().String(), category, obj.Tags, lat, lon))
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return builder.Build(), nil
}

// foodCategory returns the category of a place to eat, or false if the tags
// do not describe one or the place is permanently closed.
func foodCategory(tags osm.Tags) (string, bool) {
	category := tags.Find("amenity")
	if !slices.Contains(foodAmenities, category) {
		category = tags.Find("shop")
		if !slices.Contains(foodShops, category) {
			return "", false
		}
	}
	// Only checked for places to eat, not for every node of every road.
	if permanentlyClosed(tags, time.Now()) {
		return "", false
	}
	return category, true
}

// permanentlyClosed reports whether the tags mark a place as closed for good.
//
// Most closed places are retagged in OSM (e.g. amenity=restaurant becomes
// disused:amenity=restaurant) and never reach this point, because the
// osmium filter drops them. This catches the ones that kept their amenity
// or shop tag but say elsewhere that they are closed.
func permanentlyClosed(tags osm.Tags, now time.Time) bool {
	if tags.Find("disused") == "yes" || tags.Find("abandoned") == "yes" || tags.Find("closed") == "yes" {
		return true
	}
	if oh := tags.Find("opening_hours"); oh == "closed" || oh == "off" {
		return true
	}

	// end_date is a year, year-month or full date (2023, 2023-02, 2023-02-26).
	// Dates in this format sort as text, so compare with today in the same
	// precision: the place is closed once that period is over.
	if end := tags.Find("end_date"); len(end) == 4 || len(end) == 7 || len(end) == 10 {
		today := now.Format("2006-01-02")
		return end < today[:len(end)]
	}
	return false
}

func newPlace(id, category string, tags osm.Tags, lat, lon float64) methods.Place {
	return methods.Place{
		ID:           id,
		Name:         tags.Find("name"),
		Category:     category,
		Address:      address(tags),
		Cuisine:      tags.Find("cuisine"),
		OpeningHours: tags.Find("opening_hours"),
		Website:      tags.Find("website"),
		Lat:          lat,
		Lon:          lon,
	}
}

// address formats the addr:* tags as "street number, postcode city". Parts
// that are missing in OSM are left out; without a street it returns "",
// because a loose house number or city is not a usable address.
func address(tags osm.Tags) string {
	street := tags.Find("addr:street")
	if street == "" {
		return ""
	}
	line := strings.TrimSpace(street + " " + tags.Find("addr:housenumber"))
	city := strings.TrimSpace(tags.Find("addr:postcode") + " " + tags.Find("addr:city"))
	if city == "" {
		return line
	}
	return line + ", " + city
}

// centre returns the average coordinate of a way's nodes, used as the
// location of places mapped as a building outline.
func centre(b *methods.GraphBuilder, nodes []int32) (lat, lon float64) {
	for _, n := range nodes {
		nLat, nLon := b.NodeCoords(n)
		lat += nLat
		lon += nLon
	}
	count := float64(len(nodes))
	return lat / count, lon / count
}

// roadAccess returns which modes may use a road from its first node to its
// last (forward) and in the other direction (backward).
func roadAccess(tags osm.Tags) (forward, backward methods.Mode) {
	highway := tags.Find("highway")
	if !slices.Contains(routableHighways, highway) {
		return 0, 0 // not a road we route over (e.g. "construction", or a building)
	}

	access := tags.Find("access")
	vehicle := tags.Find("vehicle")
	var modes methods.Mode
	if allowed(slices.Contains(footRoads, highway), access, tags.Find("foot")) {
		modes |= methods.Foot
	}
	if allowed(slices.Contains(bikeRoads, highway), access, vehicle, tags.Find("bicycle")) {
		modes |= methods.Bike
	}
	if allowed(slices.Contains(carRoads, highway), access, vehicle,
		tags.Find("motor_vehicle"), tags.Find("motorcar")) {
		modes |= methods.Car
	}

	forward, backward = modes, modes

	// One-way streets: only for vehicles, pedestrians may always walk both ways.
	oneway := tags.Find("oneway")
	if oneway == "" {
		junction := tags.Find("junction")
		if junction == "roundabout" || junction == "circular" ||
			highway == "motorway" || highway == "motorway_link" {
			oneway = "yes"
		}
	}

	restricted := methods.Car
	if tags.Find("oneway:bicycle") != "no" {
		restricted |= methods.Bike
	}

	switch oneway {
	case "yes", "1", "true":
		backward &^= restricted
	case "-1", "reverse":
		forward &^= restricted
	}

	return forward, backward
}

// allowed decides if a mode may use a road. def is the default for the road
// type; tags are checked from general to specific (e.g. access, vehicle,
// bicycle), so the most specific tag that is set wins.
func allowed(def bool, tags ...string) bool {
	result := def
	for _, value := range tags {
		switch value {
		case "":
			// not set, keep what we had
		case "no", "private", "agricultural", "forestry", "delivery", "use_sidepath":
			result = false
		default: // yes, designated, permissive, destination, customers, ...
			result = true
		}
	}
	return result
}
