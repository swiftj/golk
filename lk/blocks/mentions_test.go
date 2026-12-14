package blocks

import (
	"encoding/json"
	"testing"

	"github.com/swiftj/golk/lk/internal/opt"
)

// Mentions finds every mention run, at any depth and in key-value rows.
func TestMentions(t *testing.T) {
	const page = `[
{"kind":"paragraph","content":[{"text":"a "},{"mention":{"resourceId":"r1"}}]},
{"kind":"heading","level":2,"content":[{"mention":{"resourceId":"r2"}}]},
{"kind":"bulletList","children":[{"kind":"listItem","children":[{"kind":"paragraph","content":[{"mention":{"resourceId":"r3"}}]}]}]},
{"kind":"taskList","children":[{"kind":"taskItem","checked":false,"content":[{"mention":{"resourceId":"r4"}}]}]},
{"kind":"table","children":[{"kind":"tableRow","children":[{"kind":"tableCell","children":[{"kind":"paragraph","content":[{"mention":{"resourceId":"r5"}}]}]}]}]},
{"kind":"secret","children":[{"kind":"paragraph","content":[{"mention":{"resourceId":"r6"}}]}]},
{"kind":"keyValue","rows":[{"key":"Ruler","content":[{"mention":{"resourceId":"r7"}}]}]},
{"kind":"infobox","rows":[{"kind":"keyValue","title":"Facts","rows":[{"key":"Home","content":[{"mention":{"resourceId":"r8"}}]}]}]},
{"kind":"unsupported","id":"u1"}]`
	var l List
	if err := json.Unmarshal([]byte(page), &l); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range Mentions(l) {
		got = append(got, m.ResourceID)
		m.Label = opt.Some("x")
	}
	want := []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	// The pointers are the page's own runs.
	for _, m := range Mentions(l) {
		if v, ok := m.Label.Get(); !ok || v != "x" {
			t.Errorf("%s: a change through Mentions did not reach the page", m.ResourceID)
		}
	}
}
