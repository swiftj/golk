package mcpserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/testutil"
)

const (
	chatPage = `{"data":[{"id":"m2","text":"Session moved to Friday","userId":"u2","createdAt":"2026-12-01T19:00:00Z","reactions":[{"emoji":"👍","count":2,"userIds":["u1","u2"]}],"apiKey":null},` +
		`{"id":"m1","text":"Recap posted","userId":"u1","createdAt":"2026-11-30T10:00:00Z","apiKey":{"name":"lk-mcp"}}],"hasMore":true,"nextCursor":"c2"}`
	chatSent = `{"id":"m3","text":"See you Friday","userId":"u1","createdAt":"2026-12-02T10:00:00Z","apiKey":{"name":"lk-mcp"}}`
)

// read_chat lists a page, resolves author names and reports the unread count.
func TestChat_X_TOOL_10_Read(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(chatPage), wtOK(`{"count":3}`), wtOK(amMembers))
	got := wtMustOK(t, h, "read_chat", map[string]any{"limit": 2, "cursor": "c1"})
	for _, want := range []string{"2 message(s), newest first; 3 unread for this key.",
		"- [m2] Jake, 2026-12-01T19:00:00Z: Session moved to Friday (👍 2)",
		"- [m1] Finn via key lk-mcp, 2026-11-30T10:00:00Z: Recap posted",
		"Older messages: pass cursor c2."} {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q:\n%s", want, got)
		}
	}
	reqs := h.lk.Requests()
	wtReq(t, reqs[0], http.MethodGet, amPath+"/chat/messages", "cursor=c1&limit=2", "")
	wtReq(t, reqs[1], http.MethodGet, amPath+"/chat/unread", "", "")
	wtMustFail(t, h, "read_chat", map[string]any{"limit": 101}, "1 to 100")
}

// X-TOOL-10: send_chat_message runs the guard every time; a refusal or a dry
// run sends nothing.
func TestChat_X_TOOL_10_SendGuarded(t *testing.T) {
	h := newHarness(t)
	h.guard.terms = []string{"Zorblax"}
	wtRefused(t, h, wtMustFail(t, h, "send_chat_message", map[string]any{"text": "Zorblax is the traitor"}, "spoiler guard"))
	wtRefused(t, h, wtMustFail(t, h, "send_chat_message", map[string]any{"text": "Zorblax again", "dry_run": true}, "spoiler guard"))
	if got := wtMustOK(t, h, "send_chat_message", map[string]any{"text": "See you Friday", "dry_run": true}); !strings.Contains(got, "Nothing was sent") {
		t.Errorf("text %q", got)
	}
	if n := len(h.lk.Requests()); n != 0 {
		t.Fatalf("%d requests before a real send", n)
	}
	h.lk.Enqueue(testutil.JSON(http.StatusCreated, chatSent))
	if got := wtMustOK(t, h, "send_chat_message", map[string]any{"text": "See you Friday"}); !strings.Contains(got, "Posted message m3") {
		t.Errorf("text %q", got)
	}
	w := h.writes()
	wtReq(t, w[0], http.MethodPost, amPath+"/chat/messages", "", `{"text":"See you Friday"}`)
	if w[0].Header.Get("Idempotency-Key") == "" {
		t.Error("send has no Idempotency-Key")
	}
	wtMustFail(t, h, "send_chat_message", map[string]any{"text": "  "}, "text is empty")
	wtMustFail(t, h, "send_chat_message", map[string]any{"text": strings.Repeat("a", 2001)}, "at most 2000")
}

// The other chat writes: react, delete and mark read, with dry runs that
// send nothing.
func TestChat_X_TOOL_10_OtherWrites(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"react_to_chat_message", map[string]any{"message_id": "m1", "emoji": "🎲", "dry_run": true}},
		{"delete_chat_message", map[string]any{"message_id": "m1", "dry_run": true}},
		{"mark_chat_read", map[string]any{"dry_run": true}},
	} {
		if got := wtMustOK(t, h, c.tool, c.args); !strings.Contains(got, "Dry run") {
			t.Errorf("%s: %q", c.tool, got)
		}
	}
	if n := len(h.lk.Requests()); n != 0 {
		t.Fatalf("dry runs sent %d requests", n)
	}
	h.lk.Enqueue(wtOK(`{"messageId":"m1","reactions":[{"emoji":"🎲","count":1,"userIds":["u1"]}]}`), noContentReply(), noContentReply())
	if got := wtMustOK(t, h, "react_to_chat_message", map[string]any{"message_id": "m1", "emoji": "🎲"}); !strings.Contains(got, "reactions now: 🎲 1") {
		t.Errorf("text %q", got)
	}
	wtMustOK(t, h, "delete_chat_message", map[string]any{"message_id": "m1"})
	wtMustOK(t, h, "mark_chat_read", map[string]any{})
	w := h.writes()
	wtReq(t, w[0], http.MethodPost, amPath+"/chat/messages/m1/reactions", "", `{"emoji":"🎲"}`)
	wtReq(t, w[1], http.MethodDelete, amPath+"/chat/messages/m1", "", "")
	wtReq(t, w[2], http.MethodPost, amPath+"/chat/read", "", "")
	wtMustFail(t, h, "react_to_chat_message", map[string]any{"message_id": "m1", "emoji": ""}, "1 to 10")
	wtMustFail(t, h, "delete_chat_message", map[string]any{"message_id": ""}, "message_id is required")
}

// X-TOOL-11: a chat 404 says chat may be off.
func TestChat_X_TOOL_11_NotFoundHint(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(testutil.JSON(http.StatusNotFound, `{"message":"Not found","code":"NOT_FOUND","requestId":"rq9"}`))
	got := wtMustFail(t, h, "read_chat", map[string]any{}, "panelChat")
	if !strings.Contains(got, "NOT_FOUND") || !strings.Contains(got, "rq9") {
		t.Errorf("text %q", got)
	}
}

// X-RO-01: read-only mode keeps read_chat and drops the chat writes.
func TestChat_X_RO_01_ReadOnly(t *testing.T) {
	h := newHarness(t, readOnlyMode())
	res, err := h.cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range res.Tools {
		have[tool.Name] = true
	}
	if !have["read_chat"] || have["send_chat_message"] || have["react_to_chat_message"] || have["delete_chat_message"] || have["mark_chat_read"] {
		t.Errorf("read-only tools %v", have)
	}
}
