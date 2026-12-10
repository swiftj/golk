package blocks

import (
	"encoding/json"
	"testing"
)

func TestRun_C_RUN_05_Icon(t *testing.T) {
	in := `[{"text":"Loved by "},{"icon":{"name":"fas fa-heart"},"color":"#EC4899","highlight":"#000000"},{"icon":{"name":"fas fa-star","size":2},"spin":true},{"icon":null}]`
	var rs Runs
	if err := json.Unmarshal([]byte(in), &rs); err != nil {
		t.Fatal(err)
	}
	ic, ok := rs[1].(*Icon)
	if !ok || ic.Name != "fas fa-heart" || ic.Color.Or("") != "#EC4899" || ic.Highlight.Or("") != "#000000" {
		t.Fatalf("icon run = %#v", rs[1])
	}
	if HasUnmodelled(ic) {
		t.Error("a plain icon reports unmodelled fields")
	}
	if ic2, ok := rs[2].(*Icon); !ok || !HasUnmodelled(ic2) {
		t.Errorf("icon with extra fields = %#v", rs[2])
	}
	if _, ok := rs[3].(*RawRun); !ok {
		t.Errorf("icon:null = %#v, want RawRun", rs[3])
	}
	if out := mustEncode(t, rs); !sameJSON(t, out, []byte(in)) {
		t.Errorf("re-encoded %s", out)
	}
	if got := RunsText(rs); got != "Loved by " {
		t.Errorf("plain text = %q", got)
	}
	encodes(t, Color("#112233", InlineIcon("fas fa-crown")), `[{"icon":{"name":"fas fa-crown"},"color":"#112233"}]`)
	encodes(t, Bold(InlineIcon("fas fa-crown")), `[{"icon":{"name":"fas fa-crown"}}]`)
}

func TestRun_C_RUN_05_IconInKeyValueRow(t *testing.T) {
	in := `[{"kind":"keyValue","id":"kv","rows":[{"id":"r","key":"Mood","content":[{"icon":{"name":"fas fa-face-smile"}},{"text":" happy"}]}]}]`
	var l List
	if err := json.Unmarshal([]byte(in), &l); err != nil {
		t.Fatal(err)
	}
	kv := l[0].(*KeyValueBlock)
	if _, ok := kv.Rows[0].Content[0].(*Icon); !ok {
		t.Fatalf("row run = %#v", kv.Rows[0].Content[0])
	}
	if out := mustEncode(t, l); !sameJSON(t, out, []byte(in)) {
		t.Errorf("re-encoded %s", out)
	}
}
