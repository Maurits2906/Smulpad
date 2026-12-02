package endpoints

import (
	"fmt"
	"net/http"

	"Maurits2906/Smulpad/api/methods"
)

// foodCategories maps the ?category= values to the place categories they
// include. nil means all categories.
var foodCategories = map[string][]string{
	"all":        nil,
	"ice_cream":  {"ice_cream"},
	"drinks":     {"cafe", "bar", "pub"},
	"restaurant": {"restaurant"},
	"fast_food":  {"fast_food", "food_court"},
}

// Food handles GET /food/{mode}: the nearest places to eat, measured over
// the road for foot, bike or car, optionally filtered with ?category=.
// See docs/openapi.yaml for the parameters.
//
// graph returns the current graph; it is called for every request, because
// the daily refresh replaces the graph.
func Food(graph func() *methods.Graph) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		category := r.URL.Query().Get("category")
		if category == "" {
			category = "all"
		}

		categories, ok := foodCategories[category]
		if !ok {
			methods.WriteError(w, http.StatusBadRequest,
				fmt.Sprintf("unknown category %q (use all, ice_cream, drinks, restaurant or fast_food)", category))
			return
		}

		searchHandler(graph(), categories)(w, r)
	}
}
