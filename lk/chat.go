package lk

import (
	"context"
	"iter"
	"net/url"
	"strconv"
	"time"

	"github.com/swiftj/golk/lk/internal/gen"
	"github.com/swiftj/golk/lk/internal/opt"
)

// ChatService is the project chat (DECISIONS.md D-026). Every member of the
// project reads it. Every chat call answers ErrNotFound while the project's
// panelChat feature is off.
type ChatService struct{ c *Client }

// ChatMessage is a message in the project chat. APIKey is nil for a message
// a member sent from the app; for one sent with an API key, UserID is the
// member who created the key.
type ChatMessage struct {
	ID        string
	Text      string
	UserID    string
	CreatedAt time.Time
	Reactions []ChatReaction
	APIKey    *ChatAPIKey
}

// ChatAPIKey is the API key a message was sent with. Name is empty and
// Deleted true when the key has since been deleted.
type ChatAPIKey struct {
	Name    string
	Deleted bool
}

// ChatReaction is one emoji reacted with, and the members who reacted.
type ChatReaction struct {
	Emoji   string
	Count   int
	UserIDs []string
}

// ChatListParams pages Chat.List.
type ChatListParams struct {
	// Limit is the page size (1–100). Zero uses the server default (50).
	Limit int
	// Cursor starts at the page a previous Page.NextCursor names, with the
	// same Limit. Empty starts at the newest messages.
	Cursor string
}

// List returns one page of messages, newest first: the first page, or the
// one Cursor names. Deleted messages are not listed.
func (s *ChatService) List(ctx context.Context, p ChatListParams, opts ...CallOption) (*Page[ChatMessage], error) {
	q := url.Values{}
	if p.Limit != 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	pg := &pager[gen.ChatMessageList, ChatMessage]{
		c: s.c, tmpl: gen.OpListChatMessages.Path, query: q, opts: opts,
		items: func(w gen.ChatMessageList) ([]ChatMessage, opt.Optional[bool], opt.Nullable[string]) {
			out := make([]ChatMessage, len(w.Data))
			for i, m := range w.Data {
				out[i] = chatMessageFromWire(m)
			}
			return out, w.HasMore, w.NextCursor
		},
	}
	return pg.page(ctx, p.Cursor)
}

// All iterates over every message from p's page back to the oldest,
// fetching pages as it goes.
func (s *ChatService) All(ctx context.Context, p ChatListParams, opts ...CallOption) iter.Seq2[ChatMessage, error] {
	return iterate(ctx, func(ctx context.Context) (*Page[ChatMessage], error) { return s.List(ctx, p, opts...) })
}

// Send posts text (1–2000 characters) to the project chat as the caller.
// A message sent with an API key shows in the app as sent via that key.
func (s *ChatService) Send(ctx context.Context, text string, opts ...CallOption) (*ChatMessage, error) {
	var w gen.ChatMessage
	if err := s.c.call(ctx, gen.OpSendChatMessage.Method, gen.OpSendChatMessage.Path, nil,
		request{body: gen.SendMessageParams{Text: text}, out: &w}, opts); err != nil {
		return nil, err
	}
	m := chatMessageFromWire(w)
	return &m, nil
}

// Delete marks a message deleted, so List no longer shows it. It needs the
// ADMIN role.
func (s *ChatService) Delete(ctx context.Context, messageID string, opts ...CallOption) error {
	return s.c.call(ctx, gen.OpDeleteChatMessage.Method, gen.OpDeleteChatMessage.Path,
		map[string]string{"messageId": messageID}, request{}, opts)
}

// ToggleReaction adds the caller's emoji reaction to a message, or removes
// it when it is already there, and returns the message's full reaction list.
func (s *ChatService) ToggleReaction(ctx context.Context, messageID, emoji string, opts ...CallOption) ([]ChatReaction, error) {
	var w gen.ReactionResult
	if err := s.c.call(ctx, gen.OpToggleChatReaction.Method, gen.OpToggleChatReaction.Path,
		map[string]string{"messageId": messageID}, request{body: gen.ToggleReactionParams{Emoji: emoji}, out: &w}, opts); err != nil {
		return nil, err
	}
	return chatReactionsFromWire(w.Reactions), nil
}

// Unread returns how many messages others have posted since the caller last
// called MarkRead. An API key has its own read cursor.
func (s *ChatService) Unread(ctx context.Context, opts ...CallOption) (int, error) {
	var w gen.UnreadCount
	if err := s.c.call(ctx, gen.OpGetChatUnreadCount.Method, gen.OpGetChatUnreadCount.Path, nil, request{out: &w}, opts); err != nil {
		return 0, err
	}
	return int(w.Count), nil
}

// MarkRead moves the caller's read cursor to now. Called with an API key, it
// moves that key's cursor, not its creator's.
func (s *ChatService) MarkRead(ctx context.Context, opts ...CallOption) error {
	return s.c.call(ctx, gen.OpMarkChatRead.Method, gen.OpMarkChatRead.Path, nil, request{}, opts)
}

func chatMessageFromWire(w gen.ChatMessage) ChatMessage {
	m := ChatMessage{
		ID: w.ID, Text: w.Text.Or(""), UserID: w.UserID.Or(""),
		CreatedAt: utc(w.CreatedAt.Or(time.Time{})),
		Reactions: chatReactionsFromWire(w.Reactions.Or(nil)),
	}
	if k, ok := w.APIKey.Get(); ok {
		name, named := k.Name.Get()
		m.APIKey = &ChatAPIKey{Name: name, Deleted: !named}
	}
	return m
}

func chatReactionsFromWire(rs []gen.ChatReaction) []ChatReaction {
	out := make([]ChatReaction, len(rs))
	for i, r := range rs {
		out[i] = ChatReaction{Emoji: r.Emoji, Count: int(r.Count), UserIDs: r.UserIDs}
	}
	return out
}
