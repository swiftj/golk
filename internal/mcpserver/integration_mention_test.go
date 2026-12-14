//go:build integration

package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/sandbox"
	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
)

// TestIntegration_MentionLabels_X_TOOL_14_X_TOOL_15 checks, against the
// real API, that a mention written through a tool is stored with the
// label LegendKeeper's reader draws (D-028), that an unknown id is
// refused, and that repair_mentions labels a mention written without one.
// The reader itself is a browser app behind a bot check, so the test reads
// the stored document: the reader shows a mention's text field.
func TestIntegration_MentionLabels_X_TOOL_14_X_TOOL_15(t *testing.T) {
	cs, c, ctx := session(t), sandbox.Client(t), sandbox.Ctx(t)
	hidden := true
	targetName := sandbox.Name("Mention target")
	tgt := mustOK(t, cs, "create_resource", map[string]any{"name": targetName, "is_hidden": hidden})
	tid, _ := tgt.out["resource_id"].(string)
	if tid == "" {
		t.Fatalf("create_resource %v", tgt.out)
	}
	sandbox.Cleanup(t, tid)

	md := "One of [whatever]{mention=" + tid + "}, called a test.\n\n:::secret\nDM only: []{mention=" + tid + "}\n:::\n"
	page := mustOK(t, cs, "create_resource", map[string]any{"name": sandbox.Name("Mention page"), "is_hidden": hidden, "page_markdown": md})
	rid, _ := page.out["resource_id"].(string)
	if rid == "" {
		t.Fatalf("create_resource %v", page.out)
	}
	sandbox.Cleanup(t, rid)
	r, err := c.Resources.Get(ctx, rid)
	if err != nil {
		t.Fatal(err)
	}
	ref := lk.DocRef{ResourceID: rid, DocumentID: r.Documents[0].ID}
	labels := func() []string {
		t.Helper()
		db, err := c.Documents.GetBlocks(ctx, ref)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range blocks.Mentions(db.Blocks) {
			out = append(out, m.Label.Or("<none>"))
		}
		return out
	}
	if got := labels(); len(got) != 2 || got[0] != targetName || got[1] != targetName {
		t.Fatalf("stored mention labels %q, want two of %q", got, targetName)
	}

	// An id that names nothing is refused before anything is created.
	bad := call(t, cs, "create_resource", map[string]any{"name": sandbox.Name("Mention refused"), "is_hidden": hidden,
		"page_markdown": "See [x]{mention=zzzzzzzz}.\n"})
	if !bad.err || !strings.Contains(bad.text, "mention=zzzzzzzz names no resource") {
		t.Errorf("unknown id: error=%v text=%s", bad.err, bad.text)
	}

	// A mention written without a label, as older versions did, is
	// repaired.
	var bare blocks.List
	raw := `[{"kind":"paragraph","content":[{"text":"One of "},{"mention":{"resourceId":"` + tid + `"}},{"text":"."}]}]`
	if err := json.Unmarshal([]byte(raw), &bare); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Documents.ReplaceBlocks(ctx, ref, bare); err != nil {
		t.Fatal(err)
	}
	if got := labels(); len(got) != 1 || got[0] != "<none>" {
		t.Fatalf("the bare mention reads back with labels %q", got)
	}
	dry := mustOK(t, cs, "repair_mentions", map[string]any{"resource_id": rid, "dry_run": true})
	if !strings.Contains(dry.text, "would label 1 mention(s)") || labels()[0] != "<none>" {
		t.Errorf("dry run: %s; labels %q", dry.text, labels())
	}
	fix := mustOK(t, cs, "repair_mentions", map[string]any{"resource_id": rid})
	if got := labels(); !strings.Contains(fix.text, "Labelled 1 mention(s)") || got[0] != targetName {
		t.Errorf("repair: %s; labels %q", fix.text, got)
	}
}
