package tests

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

// A person who only has the draft must be able to use every operation, so these
// tests compare the fields that the draft names with those that the programs use.

// results are what the operations answer with. call_service has the result of another operation.
var results = map[string]any{
	"describe": protocol.Description{}, "request_access": protocol.GrantResult{}, "list_access": protocol.GrantList{},
	"decide_access": protocol.GrantResult{}, "listen": protocol.ItemList{}, "publish": protocol.ItemResult{},
	"inspect_queue": protocol.ItemList{}, "write_item": protocol.ItemResult{}, "pull_item": protocol.PullResult{},
	"ack_item": protocol.AckResult{}, "issue_token": protocol.TokenResult{}, "search": protocol.ServiceList{},
	"get_service": protocol.ServiceResult{}, "list_apps": protocol.AppList{}, "remove_app": protocol.AppList{},
}

// objects are described in a section of their own.
var objects = []struct {
	file, section string
	value         any
}{
	{"messages.md", "Network object", protocol.NetworkInfo{}},
	{"messages.md", "Interfaces object", protocol.Interfaces{}},
	{"messages.md", "Operation object", protocol.Operation{}},
	{"messages.md", "Grant object", protocol.Grant{}},
	{"messages.md", "Item object", protocol.Item{}},
	{"messages.md", "Reply object", protocol.Reply{}},
	{"messages.md", "App object", protocol.App{}},
	{"records.md", "Identity", protocol.Identity{}},
	{"records.md", "Service", protocol.Service{}},
	{"records.md", "Channel", protocol.Channel{}},
	{"delivery.md", "Broadcast", protocol.Connection{}},
	{"views.md", "View object", protocol.View{}},
}

func TestDraftNamesEveryField(t *testing.T) {
	inputs, answers := map[string][]string{}, map[string][]string{}
	page := sections(t, "messages.md")
	for name, body := range page {
		inputs[name], answers[name] = rows(body, "Input"), rows(body, "Result")
	}
	compare := func(what string, got, want []string) {
		t.Helper()
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the draft has %v, the programs use %v", what, got, want)
		}
	}
	each(t, "operations", func(w *world) {
		r, _ := w.serve(text())
		for _, at := range []string{w.rootURL, r.url} {
			d, err := w.stranger().Describe(w.ctx, at)
			w.code("describe", err, "")
			for _, op := range d.Operations {
				heading := op.Name
				if d.Role == "network" && (op.Name == "connect" || op.Name == "request_access") {
					heading += " at the root"
				}
				if _, ok := page[heading]; !ok {
					w.t.Errorf("the draft has no section %q", heading)
					continue
				}
				var schema struct {
					Properties map[string]any `json:"properties"`
					Required   []string       `json:"required"`
				}
				if err := json.Unmarshal(op.Input, &schema); err != nil {
					w.t.Fatal(err)
				}
				var want []string
				for name := range schema.Properties {
					if !slices.Contains(schema.Required, name) {
						name += "?"
					}
					want = append(want, name)
				}
				if op.Name == "write_item" { // which of the three it needs depends on the queue
					want = slices.DeleteFunc(want, func(s string) bool { return strings.HasPrefix(s, "content") || s == "media_type?" })
					want = append(want, "content", "content_base64", "media_type")
				}
				got := slices.Clone(inputs[heading])
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					w.t.Errorf("input of %s: the draft has %v, the programs use %v", heading, got, want)
				}
				if value, ok := results[op.Name]; ok {
					got, want := plainNames(answers[op.Name]), fields(value)
					if !slices.Equal(got, want) {
						w.t.Errorf("result of %s: the draft has %v, the programs use %v", op.Name, got, want)
					}
				} else if op.Name != "connect" && op.Name != "call_service" {
					w.t.Errorf("add the result of %s to this test", op.Name)
				}
			}
		}
	})
	for _, o := range objects {
		compare(o.section, plainNames(rows(sections(t, o.file)[o.section], "Field")), fields(o.value))
	}
}

// fields returns the names that a value has as JSON.
func fields(value any) []string {
	var out []string
	for t, i := reflect.TypeOf(value), 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func plainNames(names []string) []string {
	out := []string{}
	for _, n := range names {
		out = append(out, strings.TrimSuffix(n, "?"))
	}
	slices.Sort(out)
	return out
}

// sections splits a page of the draft at its headings.
func sections(t *testing.T, file string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../spec/draft/" + file)
	if err != nil {
		t.Fatal(err)
	}
	out, heading := map[string]string{}, ""
	for line := range strings.Lines(string(raw)) {
		if title, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), " "); ok && line[0] == '#' {
			heading = strings.TrimSpace(title)
			continue
		}
		out[heading] += line
	}
	return out
}

var nameCell = regexp.MustCompile("^`([a-z_0-9]+)`$")

// rows returns the names in the first column of the table with that header. An
// optional field ends with a question mark.
func rows(body, header string) []string {
	var out []string
	inside := false
	for line := range strings.Lines(body) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		first := strings.TrimSpace(cells[0])
		switch m := nameCell.FindStringSubmatch(first); {
		case !strings.HasPrefix(line, "|"):
			inside = false
		case first == header:
			inside = true
		case inside && m != nil:
			name := m[1]
			if strings.HasPrefix(strings.TrimSpace(cells[len(cells)-1]), "Optional") {
				name += "?"
			}
			out = append(out, name)
		}
	}
	return out
}
