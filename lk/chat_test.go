package lk

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/swiftj/golk/internal/testutil"
)

const chatMsg = `{"id":"m1","text":"Session at 7","userId":"u1","createdAt":"2026-12-01T19:00:00Z",` +
	`"reactions":[{"emoji":"👍","count":2,"userIds":["u1","u2"]}],"apiKey":{"name":"lk-mcp"}}`

func TestChat(t *testing.T) {
	runWiki(t, []wikiCase{
		{name: "C-CHAT-01 list is server-paged", reply: testutil.JSON(200, `{"data":[`+chatMsg+`,{"id":"m0","text":"hi","userId":"u2","apiKey":null},{"id":"m-1","apiKey":{"name":null}}],"hasMore":true,"nextCursor":"c2"}`),
			call: func(ctx context.Context, c *Client) (any, error) {
				return c.Chat.List(ctx, ChatListParams{Limit: 3, Cursor: "c1"})
			},
			method: "GET", path: pP + "/chat/messages", query: "cursor=c1&limit=3",
			check: func(t *testing.T, v any) {
				p := v.(*Page[ChatMessage])
				if !p.HasMore || p.NextCursor != "c2" || len(p.Items) != 3 {
					t.Fatalf("page = %+v", p)
				}
				m := p.Items[0]
				if m.ID != "m1" || m.Text != "Session at 7" || m.UserID != "u1" || !m.CreatedAt.Equal(time.Date(2026, 12, 1, 19, 0, 0, 0, time.UTC)) ||
					m.CreatedAt.Location() != time.UTC || m.APIKey == nil || *m.APIKey != (ChatAPIKey{Name: "lk-mcp"}) {
					t.Errorf("message = %+v", m)
				}
				if len(m.Reactions) != 1 || m.Reactions[0].Emoji != "👍" || m.Reactions[0].Count != 2 || !slices.Equal(m.Reactions[0].UserIDs, []string{"u1", "u2"}) {
					t.Errorf("reactions = %+v", m.Reactions)
				}
				if p.Items[1].APIKey != nil {
					t.Errorf("app message has key %+v", p.Items[1].APIKey)
				}
				if k := p.Items[2].APIKey; k == nil || !k.Deleted || k.Name != "" {
					t.Errorf("deleted key = %+v", k)
				}
			}},
		{name: "C-CHAT-02 send", reply: testutil.JSON(201, chatMsg),
			call:   func(ctx context.Context, c *Client) (any, error) { return c.Chat.Send(ctx, "Session at 7") },
			method: "POST", path: pP + "/chat/messages", keyed: true, body: `{"text":"Session at 7"}`,
			check: func(t *testing.T, v any) {
				if m := v.(*ChatMessage); m.ID != "m1" {
					t.Errorf("message = %+v", m)
				}
			}},
		{name: "C-CHAT-03 delete", reply: noContent(),
			call:   func(ctx context.Context, c *Client) (any, error) { return nil, c.Chat.Delete(ctx, "m1") },
			method: "DELETE", path: pP + "/chat/messages/m1"},
		{name: "C-CHAT-04 toggle reaction", reply: testutil.JSON(200, `{"messageId":"m1","reactions":[{"emoji":"🎲","count":1,"userIds":["u9"]}]}`),
			call:   func(ctx context.Context, c *Client) (any, error) { return c.Chat.ToggleReaction(ctx, "m1", "🎲") },
			method: "POST", path: pP + "/chat/messages/m1/reactions", keyed: true, body: `{"emoji":"🎲"}`,
			check: func(t *testing.T, v any) {
				if rs := v.([]ChatReaction); len(rs) != 1 || rs[0].Emoji != "🎲" || rs[0].Count != 1 {
					t.Errorf("reactions = %+v", rs)
				}
			}},
		{name: "C-CHAT-05 unread", reply: testutil.JSON(200, `{"count":4}`),
			call:   func(ctx context.Context, c *Client) (any, error) { return c.Chat.Unread(ctx) },
			method: "GET", path: pP + "/chat/unread",
			check: func(t *testing.T, v any) {
				if n := v.(int); n != 4 {
					t.Errorf("unread = %d", n)
				}
			}},
		{name: "C-CHAT-05 mark read", reply: noContent(),
			call:   func(ctx context.Context, c *Client) (any, error) { return nil, c.Chat.MarkRead(ctx) },
			method: "POST", path: pP + "/chat/read", keyed: true},
	})
}

// C-CHAT-01 / C-PAGE-01: All follows the cursor with the same limit.
func TestChat_C_CHAT_01_AllPages(t *testing.T) {
	srv := testutil.NewFakeServer(t,
		testutil.JSON(200, `{"data":[{"id":"m2"}],"hasMore":true,"nextCursor":"c2"}`),
		testutil.JSON(200, `{"data":[{"id":"m1"}],"hasMore":false,"nextCursor":null}`))
	c, _ := newTestClient(t, srv)
	var ids []string
	for m, err := range c.Chat.All(context.Background(), ChatListParams{Limit: 1}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	if !slices.Equal(ids, []string{"m2", "m1"}) {
		t.Errorf("ids = %v", ids)
	}
	if q := srv.Requests()[1].RawQuery; q != "cursor=c2&limit=1" {
		t.Errorf("second page query = %q", q)
	}
}

// C-CHAT-02: the send's Idempotency-Key is reused when it is retried; a
// chat route with the feature off surfaces ErrNotFound.
func TestChat_C_CHAT_02_RetryKeyAndNotFound(t *testing.T) {
	srv := testutil.NewFakeServer(t, testutil.JSON(503, `{"message":"busy","code":"SERVICE_UNAVAILABLE"}`), testutil.JSON(201, chatMsg))
	c, _ := newTestClient(t, srv)
	if _, err := c.Chat.Send(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	rs := srv.Requests()
	if len(rs) != 2 || rs[0].Header.Get("Idempotency-Key") == "" || rs[0].Header.Get("Idempotency-Key") != rs[1].Header.Get("Idempotency-Key") {
		t.Errorf("keys %q %q", rs[0].Header.Get("Idempotency-Key"), rs[len(rs)-1].Header.Get("Idempotency-Key"))
	}
	srv = testutil.NewFakeServer(t, testutil.JSON(404, `{"message":"Not found","code":"NOT_FOUND","requestId":"rq"}`))
	c, _ = newTestClient(t, srv)
	if _, err := c.Chat.Unread(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
