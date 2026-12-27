package queue

import (
	"encoding/json"
	"testing"

	"github.com/Channel-Commons/channel-protocol/reference/protocol"
)

func TestSavedForm(t *testing.T) {
	q := New(protocol.Remove)
	for _, id := range []string{"a", "b", "c"} {
		q.Add(Entry{Item: protocol.Item{ID: id}})
	}
	now, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := json.Marshal([]*Entry(q.Entries))
	before := []byte(`{"mode":"remove","next":3,"entries":` + string(list) + `}`)
	for name, raw := range map[string][]byte{"now": now, "before": before, "empty": []byte(`{"entries":null}`)} {
		var got Queue
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var ids string
		for _, e := range got.Entries {
			ids += e.Item.ID
		}
		if want := map[string]string{"now": "abc", "before": "abc"}[name]; ids != want {
			t.Errorf("%s: read %q, not %q", name, ids, want)
		}
	}
}
