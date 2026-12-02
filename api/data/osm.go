package data

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"Maurits2906/Smulpad/api/methods"
)

const (
	// BelgiumPBFURL is the OSM extract of Belgium on Geofabrik.
	BelgiumPBFURL  = "https://download.geofabrik.de/europe/belgium-latest.osm.pbf"
	sourceFileName = "belgium-latest.osm.pbf"

	// FilteredFileName is the file FetchOSMData writes and LoadGraph reads.
	FilteredFileName = "smulpad-be.osm.pbf"
)

// FetchOSMData downloads the OSM data of Belgium to dir and filters it with
// osmium down to roads and places to eat. Returns the path of the filtered
// file. The unfiltered download is deleted afterwards.
//
// Requires osmium-tool to be installed (brew install osmium-tool).
func FetchOSMData(ctx context.Context, dir string) (string, error) {
	osmium, err := exec.LookPath("osmium")
	if err != nil {
		return "", fmt.Errorf("osmium niet gevonden, installeer met 'brew install osmium-tool': %w", err)
	}

	source := filepath.Join(dir, sourceFileName)
	filtered := filepath.Join(dir, FilteredFileName)
	// Filter to a temporary file first, so a failed refresh never damages the
	// existing data. osmium needs the .osm.pbf extension.
	tmp := filepath.Join(dir, "tmp-"+FilteredFileName)

	if err := methods.DownloadFile(ctx, BelgiumPBFURL, source); err != nil {
		return "", fmt.Errorf("OSM-data ophalen: %w", err)
	}
	defer os.Remove(source)
	defer os.Remove(tmp) // no-op after a successful rename

	// Keep the roads we route over and the places to eat. The lists live in
	// load.go, so the filter and the loader always agree.
	cmd := exec.CommandContext(ctx, osmium, "tags-filter", source,
		"w/highway="+strings.Join(routableHighways, ","),
		"nwr/amenity="+strings.Join(foodAmenities, ","),
		"nwr/shop="+strings.Join(foodShops, ","),
		"-o", tmp, "--overwrite",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("osmium tags-filter: %w", err)
	}
	if err := os.Rename(tmp, filtered); err != nil {
		return "", fmt.Errorf("bestand verplaatsen: %w", err)
	}

	return filtered, nil
}
