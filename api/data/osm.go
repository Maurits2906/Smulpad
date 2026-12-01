package data

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"Maurits2906/Smulpad/api/methods"
)

const (
	// BelgiumPBFURL is the OSM extract of Belgium on Geofabrik.
	BelgiumPBFURL    = "https://download.geofabrik.de/europe/belgium-latest.osm.pbf"
	sourceFileName   = "belgium-latest.osm.pbf"
	filteredFileName = "smulpad-be.osm.pbf"
)

// osmFilters determines which OSM objects we keep:
// roads (for routing) and places to eat.
var osmFilters = []string{
	"w/highway",
	"nwr/amenity=restaurant,fast_food,cafe,bar,pub,food_court,ice_cream",
	"nwr/shop=bakery,deli",
}

// FetchOSMData downloads the OSM data of Belgium to dir and filters it with
// osmium down to roads and places to eat. Returns the path of the filtered
// file.
//
// Requires osmium-tool to be installed (brew install osmium-tool).
func FetchOSMData(ctx context.Context, dir string) (string, error) {
	osmium, err := exec.LookPath("osmium")
	if err != nil {
		return "", fmt.Errorf("osmium niet gevonden, installeer met 'brew install osmium-tool': %w", err)
	}

	source := filepath.Join(dir, sourceFileName)
	filtered := filepath.Join(dir, filteredFileName)

	if err := methods.DownloadFile(ctx, BelgiumPBFURL, source); err != nil {
		return "", fmt.Errorf("OSM-data ophalen: %w", err)
	}

	args := append([]string{"tags-filter", source}, osmFilters...)
	args = append(args, "-o", filtered, "--overwrite")

	cmd := exec.CommandContext(ctx, osmium, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("osmium tags-filter: %w", err)
	}

	return filtered, nil
}
