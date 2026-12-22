package protocol

import "strings"

// Views are pages that AI apps show beside a tool's result, as MCP Apps
// describes. See spec/draft/views.md, whose proposal is not accepted yet.

// ToolPrefix is where a page finds what comes before the names of its tools.
const ToolPrefix = `<meta name="channel-tool-prefix" content="">`

const (
	MaxView            = 256 << 10 // bytes of a page that every network passes on
	MaxViewDescription = 200
)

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

// Check refuses a view that breaks a rule about its description or page.
func (v View) Check(page string) error {
	if err := CheckText("description", v.Description, MaxViewDescription, true); err != nil {
		return err
	}
	if page == "" || len(page) > MaxView {
		return Errorf(InvalidRequest, "a page has 1 to %d bytes", MaxView)
	}
	if len(v.Operations) > 0 && strings.Count(page, ToolPrefix) != 1 {
		return Errorf(InvalidRequest, "a page that calls operations needs %s once", ToolPrefix)
	}
	return nil
}
