package protocol

// Views are pages that AI apps show beside a tool's result, as MCP Apps
// describes. They are not part of the draft, so no record of the draft names
// them. See proposals/views.md.
//
// A service that has views lists them at GET /v1/views and serves each page at
// GET /v1/views/NAME.

type ViewList struct {
	Views []View `json:"views"`
}

type View struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Operations  []string `json:"operations"`          // the service's own operations that the page may call
	Shows       []string `json:"shows"`               // operations whose result the page shows
	PageOnly    []string `json:"page_only,omitempty"` // those of Operations that are of no use to a model
}
