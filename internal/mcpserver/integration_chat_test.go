//go:build integration

package mcpserver_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/sandbox"
	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
	"github.com/swiftj/golk/lk/markdown"
)

// TestIntegration_Chat_X_TOOL_10 reads, guards, sends, reacts to and deletes
// a chat message through MCP. It skips when chat is off for the sandbox.
func TestIntegration_Chat_X_TOOL_10(t *testing.T) {
	cs, c, ctx := session(t), sandbox.Client(t), sandbox.Ctx(t)
	if _, err := c.Chat.Unread(ctx); errors.Is(err, lk.ErrNotFound) {
		t.Skipf("chat is off for the sandbox (panelChat): %v", err)
	}
	mustRefuse(t, cs, "send_chat_message", map[string]any{"text": "Zorblax was here"}, "spoiler guard")
	text := sandbox.Name("lk-mcp chat test, deleted right away")
	sent := mustOK(t, cs, "send_chat_message", map[string]any{"text": text})
	msg, _ := sent.out["message"].(map[string]any)
	id, _ := msg["id"].(string)
	if id == "" {
		t.Fatalf("send output %v", sent.out)
	}
	t.Cleanup(func() {
		if err := c.Chat.Delete(sandbox.Ctx(t), id); err != nil && !errors.Is(err, lk.ErrNotFound) && !errors.Is(err, lk.ErrAlreadyDeleted) {
			t.Errorf("delete %s: %v", id, err)
		}
	})
	if r := mustOK(t, cs, "react_to_chat_message", map[string]any{"message_id": id, "emoji": "🎲"}); !strings.Contains(r.text, "🎲 1") {
		t.Errorf("react: %s", r.text)
	}
	if r := mustOK(t, cs, "read_chat", map[string]any{"limit": 10}); !strings.Contains(r.text, "["+id+"]") || !strings.Contains(r.text, text) {
		t.Errorf("read_chat lacks the message:\n%s", r.text)
	}
	mustOK(t, cs, "mark_chat_read", map[string]any{})
	mustOK(t, cs, "delete_chat_message", map[string]any{"message_id": id})
	if r := mustOK(t, cs, "read_chat", map[string]any{"limit": 10}); strings.Contains(r.text, "["+id+"]") {
		t.Errorf("deleted message still listed:\n%s", r.text)
	}
}

// TestIntegration_InlineIcon_M_INL_04 writes an inline icon with edit_page
// and checks read_page shows it as []{icon=…}, not lk-raw, and that an
// unchanged edit round-trips it.
func TestIntegration_InlineIcon_M_INL_04(t *testing.T) {
	cs, c, ctx := session(t), sandbox.Client(t), sandbox.Ctx(t)
	r := mustOK(t, cs, "create_resource", map[string]any{"name": sandbox.Name("Icon page"),
		"page_markdown": "Loved by []{icon=\"fas fa-heart\" color=#EC4899} everyone.\n"})
	rid, _ := r.out["resource_id"].(string)
	sandbox.Cleanup(t, rid)
	rp := mustOK(t, cs, "read_page", map[string]any{"resource_id": rid})
	if !strings.Contains(rp.text, `[]{icon="fas fa-heart" color=#EC4899}`) || strings.Contains(rp.text, "lk-raw") {
		t.Fatalf("read_page:\n%s", rp.text)
	}
	res, err := c.Resources.Get(ctx, rid)
	if err != nil {
		t.Fatal(err)
	}
	ref := lk.DocRef{ResourceID: rid, DocumentID: res.Documents[0].ID}
	page, err := markdown.Get(ctx, c, ref)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := rp.out["version"].(string)
	mustOK(t, cs, "edit_page", map[string]any{"resource_id": rid, "base_version": v, "markdown": page.Markdown + "\nMore.\n"})
	db, err := c.Documents.GetBlocks(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := db.Blocks[0].(*blocks.ParagraphBlock)
	if !ok || len(p.Content) != 3 || len(db.Blocks) != 2 {
		t.Fatalf("blocks %d, first %#v", len(db.Blocks), db.Blocks[0])
	}
	if ic, ok := p.Content[1].(*blocks.Icon); !ok || ic.Name != "fas fa-heart" || ic.Color.Or("") != "#EC4899" {
		t.Errorf("icon run %#v", p.Content[1])
	}
}
