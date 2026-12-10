package server

import (
	"net/http"
	"strconv"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
)

// Reads the page a list request selects from its query parameters.
//
// Missing parameters leave their fields zero. Fails with an error wrapping
// [registry.ErrInvalidPage] if the limit is not a number or the page is not
// valid.
func parsePage(r *http.Request) (registry.Page, error) {
	query := r.URL.Query()
	page := registry.Page{Cursor: query.Get(registry.ParamCursor)}
	if limit := query.Get(registry.ParamLimit); limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil {
			return registry.Page{}, crex.Newf(registry.ErrInvalidPage, "page limit %q is not a whole number", limit)
		}
		page.Limit = n
	}
	if err := page.Validate(); err != nil {
		return registry.Page{}, err
	}
	return page, nil
}
