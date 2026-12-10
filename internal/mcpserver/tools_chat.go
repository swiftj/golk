package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/swiftj/golk/lk"
)

// The chat tools read and write the project chat (DECISIONS.md D-026).
// Every member, players included, reads chat, so a message is always
// player-visible: send_chat_message always runs the spoiler guard
// (X-TOOL-10), and the skill tells Claude to ask before posting.

// chatOffHint replaces the generic not-found hint on chat errors
// (X-TOOL-11): every chat route answers 404 while chat is off.
const chatOffHint = "chat may be off for this project (LegendKeeper's panelChat feature), or the message doesn't exist or was deleted; read_chat lists the messages"

func chatErr(err error) error {
	if errors.Is(err, lk.ErrNotFound) {
		return &hintedError{err: err, code: lk.ErrNotFound, hint: chatOffHint}
	}
	return err
}

func (s *server) addChatTools(ms *mcp.Server, writes bool) {
	addTool(s, ms, &mcp.Tool{
		Name: "read_chat",
		Description: "Read the project chat, newest first: each message's id, author, time, text and reactions, and how many are unread for this key. " +
			"Every member, players included, reads this chat. Pass cursor to read older messages.",
		Annotations: readOnly("Read chat"),
	}, func(in ReadChatIn) string { return in.Project }, s.readChat)
	if !writes {
		return
	}
	addTool(s, ms, &mcp.Tool{
		Name: "send_chat_message",
		Description: "Post a message (1–2000 characters) to the project chat. Every member, players included, reads it, and it shows as sent via this API key. " +
			"Never post DM-only information; confirm the text with the user first. The spoiler guard checks it.",
		Annotations: &mcp.ToolAnnotations{Title: "Send chat message", DestructiveHint: boolPtr(false), IdempotentHint: false, OpenWorldHint: boolPtr(true)},
	}, func(in SendChatIn) string { return in.Project }, serial(s, s.sendChat))
	addTool(s, ms, &mcp.Tool{
		Name:        "react_to_chat_message",
		Description: "Toggle this key's emoji reaction on a chat message: it adds the reaction, or removes it when it is already there.",
		Annotations: write("React to chat message", false, false),
	}, func(in ReactChatIn) string { return in.Project }, serial(s, s.reactChat))
	addTool(s, ms, &mcp.Tool{
		Name:        "delete_chat_message",
		Description: "Delete a chat message by id (read_chat). Needs an ADMIN key. Confirm with the user first.",
		Annotations: write("Delete chat message", true, true),
	}, func(in DeleteChatIn) string { return in.Project }, serial(s, s.deleteChat))
	addTool(s, ms, &mcp.Tool{
		Name:        "mark_chat_read",
		Description: "Mark the project chat as read for this API key, so its unread count is 0 until someone posts again. It doesn't change any member's unread count.",
		Annotations: write("Mark chat read", false, true),
	}, func(in MarkChatReadIn) string { return in.Project }, serial(s, s.markChatRead))
}

// ReadChatIn is read_chat's input.
type ReadChatIn struct {
	ProjectArg
	Limit  int    `json:"limit,omitempty" jsonschema:"messages per page, 1–100; default 50"`
	Cursor string `json:"cursor,omitempty" jsonschema:"next_cursor from an earlier read_chat, for older messages"`
}

// ChatReactionOut is one emoji on a message.
type ChatReactionOut struct {
	Emoji   string   `json:"emoji"`
	Count   int      `json:"count"`
	UserIDs []string `json:"user_ids,omitempty"`
}

// ChatMessageOut is one chat message.
type ChatMessageOut struct {
	ID        string            `json:"id"`
	UserID    string            `json:"user_id,omitempty"`
	Author    string            `json:"author,omitempty"`
	Text      string            `json:"text"`
	CreatedAt string            `json:"created_at,omitempty"`
	ViaKey    string            `json:"via_api_key,omitempty"`
	Reactions []ChatReactionOut `json:"reactions,omitempty"`
}

// ReadChatOut is read_chat's output.
type ReadChatOut struct {
	Messages   []ChatMessageOut `json:"messages"`
	NextCursor string           `json:"next_cursor,omitempty"`
	Unread     int              `json:"unread"`
}

func chatMessageOut(m lk.ChatMessage, names map[string]string) ChatMessageOut {
	o := ChatMessageOut{ID: m.ID, UserID: m.UserID, Author: names[m.UserID], Text: m.Text}
	if !m.CreatedAt.IsZero() {
		o.CreatedAt = m.CreatedAt.Format(time.RFC3339)
	}
	if k := m.APIKey; k != nil {
		o.ViaKey = k.Name
		if k.Deleted {
			o.ViaKey = "(deleted key)"
		}
	}
	for _, r := range m.Reactions {
		o.Reactions = append(o.Reactions, ChatReactionOut{Emoji: r.Emoji, Count: r.Count, UserIDs: r.UserIDs})
	}
	return o
}

func chatLine(o ChatMessageOut) string {
	who := o.Author
	if who == "" {
		who = orDash(o.UserID)
	}
	if o.ViaKey != "" {
		who += " via key " + o.ViaKey
	}
	line := fmt.Sprintf("- [%s] %s, %s: %s", o.ID, who, orDash(o.CreatedAt), o.Text)
	if len(o.Reactions) > 0 {
		var rs []string
		for _, r := range o.Reactions {
			rs = append(rs, fmt.Sprintf("%s %d", r.Emoji, r.Count))
		}
		line += " (" + strings.Join(rs, ", ") + ")"
	}
	return line
}

func (s *server) readChat(ctx context.Context, c *lk.Client, in ReadChatIn) (toolResult[ReadChatOut], error) {
	var zero toolResult[ReadChatOut]
	if in.Limit < 0 || in.Limit > 100 {
		return zero, errors.New("limit must be 1 to 100")
	}
	p, err := c.Chat.List(ctx, lk.ChatListParams{Limit: in.Limit, Cursor: in.Cursor})
	if err != nil {
		return zero, chatErr(err)
	}
	unread, err := c.Chat.Unread(ctx)
	if err != nil {
		return zero, chatErr(err)
	}
	names := map[string]string{}
	if mp, err := c.Members.List(ctx); err == nil {
		for _, m := range mp.Items {
			names[m.ID] = m.Name
		}
	} else {
		s.log.Debug("read_chat: members not listed; authors shown by id", "err", err)
	}
	out := ReadChatOut{Messages: []ChatMessageOut{}, NextCursor: p.NextCursor, Unread: unread}
	var b strings.Builder
	fmt.Fprintf(&b, "%d message(s), newest first; %d unread for this key.\n", len(p.Items), unread)
	for _, m := range p.Items {
		o := chatMessageOut(m, names)
		out.Messages = append(out.Messages, o)
		b.WriteString(chatLine(o) + "\n")
	}
	if p.HasMore && p.NextCursor != "" {
		fmt.Fprintf(&b, "Older messages: pass cursor %s.\n", p.NextCursor)
	}
	return toolResult[ReadChatOut]{out: out, text: strings.TrimRight(b.String(), "\n")}, nil
}

// SendChatIn is send_chat_message's input.
type SendChatIn struct {
	ProjectArg
	DryRunArg
	Text string `json:"text" jsonschema:"the message, 1–2000 characters; every member, players included, reads it"`
}

// SendChatOut is send_chat_message's output.
type SendChatOut struct {
	Message *ChatMessageOut `json:"message,omitempty"`
	DryRun  bool            `json:"dry_run,omitempty"`
}

func (s *server) sendChat(ctx context.Context, c *lk.Client, in SendChatIn) (toolResult[SendChatOut], error) {
	var zero toolResult[SendChatOut]
	if strings.TrimSpace(in.Text) == "" {
		return zero, errors.New("text is empty")
	}
	if n := utf8.RuneCountInString(in.Text); n > 2000 {
		return zero, fmt.Errorf("text is %d characters; a chat message holds at most 2000", n)
	}
	// Chat is always player-visible (X-TOOL-10).
	if err := s.check(map[string]any{"chat": in.Text}); err != nil {
		return zero, err
	}
	if in.DryRun {
		return toolResult[SendChatOut]{out: SendChatOut{DryRun: true},
			text: "Dry run: would post this message to the project chat, where every member reads it. Nothing was sent."}, nil
	}
	m, err := c.Chat.Send(ctx, in.Text)
	if err != nil {
		return zero, chatErr(err)
	}
	o := chatMessageOut(*m, nil)
	return toolResult[SendChatOut]{out: SendChatOut{Message: &o}, text: fmt.Sprintf("Posted message %s to the project chat.", m.ID)}, nil
}

// ReactChatIn is react_to_chat_message's input.
type ReactChatIn struct {
	ProjectArg
	DryRunArg
	MessageID string `json:"message_id" jsonschema:"the message (read_chat)"`
	Emoji     string `json:"emoji" jsonschema:"the emoji, e.g. 👍 (1–10 characters)"`
}

// ReactChatOut is react_to_chat_message's output.
type ReactChatOut struct {
	MessageID string            `json:"message_id"`
	Reactions []ChatReactionOut `json:"reactions"`
	DryRun    bool              `json:"dry_run,omitempty"`
}

func (s *server) reactChat(ctx context.Context, c *lk.Client, in ReactChatIn) (toolResult[ReactChatOut], error) {
	var zero toolResult[ReactChatOut]
	if in.MessageID == "" {
		return zero, errors.New("message_id is required. Hint: read_chat lists messages")
	}
	if n := utf8.RuneCountInString(in.Emoji); n < 1 || n > 10 {
		return zero, errors.New("emoji must be 1 to 10 characters")
	}
	out := ReactChatOut{MessageID: in.MessageID, Reactions: []ChatReactionOut{}, DryRun: in.DryRun}
	if in.DryRun {
		return toolResult[ReactChatOut]{out: out, text: fmt.Sprintf("Dry run: would toggle %s on message %s. Nothing was sent.", in.Emoji, in.MessageID)}, nil
	}
	rs, err := c.Chat.ToggleReaction(ctx, in.MessageID, in.Emoji)
	if err != nil {
		return zero, chatErr(err)
	}
	var parts []string
	for _, r := range rs {
		out.Reactions = append(out.Reactions, ChatReactionOut{Emoji: r.Emoji, Count: r.Count, UserIDs: r.UserIDs})
		parts = append(parts, fmt.Sprintf("%s %d", r.Emoji, r.Count))
	}
	return toolResult[ReactChatOut]{out: out, text: fmt.Sprintf("Toggled %s on message %s; reactions now: %s.", in.Emoji, in.MessageID, orDash(strings.Join(parts, ", ")))}, nil
}

// DeleteChatIn is delete_chat_message's input.
type DeleteChatIn struct {
	ProjectArg
	DryRunArg
	MessageID string `json:"message_id" jsonschema:"the message (read_chat)"`
}

// DeleteChatOut is delete_chat_message's output.
type DeleteChatOut struct {
	MessageID string `json:"message_id"`
	DryRun    bool   `json:"dry_run,omitempty"`
}

func (s *server) deleteChat(ctx context.Context, c *lk.Client, in DeleteChatIn) (toolResult[DeleteChatOut], error) {
	var zero toolResult[DeleteChatOut]
	if in.MessageID == "" {
		return zero, errors.New("message_id is required. Hint: read_chat lists messages")
	}
	out := DeleteChatOut{MessageID: in.MessageID, DryRun: in.DryRun}
	if in.DryRun {
		return toolResult[DeleteChatOut]{out: out, text: fmt.Sprintf("Dry run: would delete chat message %s. Nothing was written.", in.MessageID)}, nil
	}
	if err := c.Chat.Delete(ctx, in.MessageID); err != nil {
		return zero, chatErr(err)
	}
	return toolResult[DeleteChatOut]{out: out, text: fmt.Sprintf("Deleted chat message %s.", in.MessageID)}, nil
}

// MarkChatReadIn is mark_chat_read's input.
type MarkChatReadIn struct {
	ProjectArg
	DryRunArg
}

// MarkChatReadOut is mark_chat_read's output.
type MarkChatReadOut struct {
	DryRun bool `json:"dry_run,omitempty"`
}

func (s *server) markChatRead(ctx context.Context, c *lk.Client, in MarkChatReadIn) (toolResult[MarkChatReadOut], error) {
	if in.DryRun {
		return toolResult[MarkChatReadOut]{out: MarkChatReadOut{DryRun: true}, text: "Dry run: would mark the chat read for this API key. Nothing was sent."}, nil
	}
	if err := c.Chat.MarkRead(ctx); err != nil {
		return toolResult[MarkChatReadOut]{}, chatErr(err)
	}
	return toolResult[MarkChatReadOut]{text: "Marked the chat read for this API key."}, nil
}
