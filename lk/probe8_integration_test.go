//go:build integration

package lk_test

// Spec refresh probes (DECISIONS.md D-026). Run with
//
//	make test-integration ARGS='-run TestProbe8 -v ./lk/'
//
// They record which inline icon names the server accepts and how it stores
// them, what a new resource's cover reads as, and whether chat is on for
// the sandbox. Chat writes only a message the test deletes.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/swiftj/golk/internal/sandbox"
	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
)

func TestProbe8_InlineIconNames(t *testing.T) {
	c, ctx := sandbox.Client(t), sandbox.Ctx(t)
	r := create(t, c, lk.ResourceCreate{Name: "Probe inline icons"})
	for _, name := range []string{"fas fa-heart", "far fa-star", "heart", "fa-heart", "fa-solid fa-crown", "fas fa-not-a-real-icon"} {
		run := &blocks.Icon{Name: name, Color: lk.Some("#EC4899")}
		_, err := c.Documents.ReplaceBlocks(ctx, firstDoc(r), blocks.List{blocks.P("a ", run, " b")})
		if err != nil {
			t.Logf("icon %q: write err=%v", name, err)
			continue
		}
		page, err := c.Documents.GetBlocks(ctx, firstDoc(r))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(page.Blocks[0].(*blocks.ParagraphBlock).Content)
		t.Logf("icon %q: accepted; read back %s", name, raw)
	}
	got, err := c.Resources.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("new resource cover = %+v", got.Cover)
}

func TestProbe8_Chat(t *testing.T) {
	c, ctx := sandbox.Client(t), sandbox.Ctx(t)
	n, err := c.Chat.Unread(ctx)
	if errors.Is(err, lk.ErrNotFound) {
		t.Skipf("chat is off for the sandbox (panelChat): %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("unread for this key: %d", n)
	m, err := c.Chat.Send(ctx, sandbox.Name("lk SDK chat probe, deleted right away"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Chat.Delete(sandbox.Ctx(t), m.ID); err != nil && !errors.Is(err, lk.ErrNotFound) && !errors.Is(err, lk.ErrAlreadyDeleted) {
			t.Errorf("delete probe message %s: %v", m.ID, err)
		}
	})
	t.Logf("sent %s userId=%s apiKey=%+v createdAt=%v", m.ID, m.UserID, m.APIKey, m.CreatedAt)
	rs, err := c.Chat.ToggleReaction(ctx, m.ID, "👍")
	t.Logf("react: %+v err=%v", rs, err)
	rs, err = c.Chat.ToggleReaction(ctx, m.ID, "👍")
	t.Logf("react again (toggles off): %+v err=%v", rs, err)
	p, err := c.Chat.List(ctx, lk.ChatListParams{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range p.Items {
		found = found || x.ID == m.ID
	}
	t.Logf("listed %d, hasMore=%v, probe message listed=%v", len(p.Items), p.HasMore, found)
	t.Logf("mark read: err=%v", c.Chat.MarkRead(ctx))
	n, err = c.Chat.Unread(ctx)
	t.Logf("unread after mark read: %d err=%v", n, err)
}
