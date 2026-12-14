//go:build integration

package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/sandbox"
	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
	"github.com/swiftj/golk/lk/markdown"
)

// TestIntegration_AutoLink_X_TOOL_09 links two entries' names on a third
// entry's page through MCP and reads the page back.
func TestIntegration_AutoLink_X_TOOL_09(t *testing.T) {
	cs, c, ctx := session(t), sandbox.Client(t), sandbox.Ctx(t)
	mk := func(name string, args map[string]any) string {
		t.Helper()
		args["name"] = name
		r := mustOK(t, cs, "create_resource", args)
		id, _ := r.out["resource_id"].(string)
		if id == "" {
			t.Fatalf("create_resource output %v", r.out)
		}
		sandbox.Cleanup(t, id)
		return id
	}
	finn := sandbox.Name("Finnick")
	ice := sandbox.Name("Glacier Court")
	alias := "Frost Hall " + strings.Fields(sandbox.Name("x"))[0]
	finnID := mk(finn, map[string]any{})
	iceID := mk(ice, map[string]any{"aliases": []string{alias}})
	// The bold name comes first: it is counted, not linked, and the plain
	// one after it gets the link.
	md := "**" + finn + "** waved.\n\n" + finn + " rode to " + alias + ", and " + finn + " again.\n"
	pageID := mk(sandbox.Name("Travel log"), map[string]any{"page_markdown": md})

	args := map[string]any{"resource_id": pageID, "targets": []string{finnID, iceID}}
	dry := mustOK(t, cs, "auto_link", map[string]any{"resource_id": pageID, "targets": []string{finnID, iceID}, "dry_run": true})
	if !strings.Contains(dry.text, "would add 2 link(s)") {
		t.Fatalf("dry run: %s", dry.text)
	}
	r := mustOK(t, cs, "auto_link", args)
	if !strings.Contains(r.text, "Added 2 link(s)") || !strings.Contains(r.text, "Skipped 1 name(s) in bold") {
		t.Fatalf("auto_link: %s", r.text)
	}

	res, err := c.Resources.Get(ctx, pageID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := markdown.Get(ctx, c, lk.DocRef{ResourceID: pageID, DocumentID: res.Documents[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	// Every new mention is labelled (D-028): the name's with the name, the
	// alias's with the alias it replaced.
	for _, want := range []string{"{mention=" + finnID + " label name=", "[" + alias + "]{mention=" + iceID + " label name="} {
		if !strings.Contains(page.Markdown, want) {
			t.Errorf("page lacks %q:\n%s", want, page.Markdown)
		}
	}
	db, err := c.Documents.GetBlocks(ctx, lk.DocRef{ResourceID: pageID, DocumentID: res.Documents[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	wantText := finn + " waved.\n" + finn + " rode to " + alias + ", and " + finn + " again."
	if got := blocks.PlainText(db.Blocks); got != wantText {
		t.Errorf("plain text\n got %q\nwant %q", got, wantText)
	}

	// Running it again finds nothing new and writes nothing.
	again := mustOK(t, cs, "auto_link", args)
	if !strings.HasPrefix(again.text, "Nothing to link") {
		t.Errorf("second run: %s", again.text)
	}
}
