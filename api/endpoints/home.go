package endpoints

import (
	"embed"
	"net/http"
)

// homePage is home.html, built into the program.
//
//go:embed home.html
var homePage []byte

// staticFiles are the images used by the home page, built into the program.
//
//go:embed static
var staticFiles embed.FS

// Home handles GET /: a web page that asks the browser for the user's
// location and shows the nearest fast food places.
func Home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(homePage)
}

// Static handles GET /static/...: the images of the home page.
var Static = http.FileServerFS(staticFiles)
