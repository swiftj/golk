package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
	"github.com/swiftj/golk/lk/markdown"
)

// Mention labels (D-028).
//
// LegendKeeper's reader draws a mention as its text label and nothing
// else: a mention without one is blank there until someone opens the page
// in the app's editor, which then stores the target's current name as the
// label of every mention on the page. So lk-mcp writes what the app would:
// every mention it writes carries its target's name as its label.

// mentionListAbove is how many unknown ids one call reads one at a time.
// With more, one listing of the project's resources costs fewer requests.
const mentionListAbove = 5

// mentionLabeller resolves the names of mention targets for one tool call,
// reading each at most once.
type mentionLabeller struct {
	c      *lk.Client
	names  map[string]string
	gone   map[string]bool
	listed bool
}

func newMentionLabeller(c *lk.Client) *mentionLabeller {
	return &mentionLabeller{c: c, names: map[string]string{}, gone: map[string]bool{}}
}

// resolve learns the names of ids, or that they name no resource.
func (ml *mentionLabeller) resolve(ctx context.Context, ids []string) error {
	var need []string
	seen := map[string]bool{}
	for _, id := range ids {
		if _, ok := ml.names[id]; ok || ml.gone[id] || seen[id] {
			continue
		}
		seen[id] = true
		need = append(need, id)
	}
	if !ml.listed && len(need) > mentionListAbove {
		for it, err := range ml.c.Resources.All(ctx, lk.ResourceListParams{Limit: 100}) {
			if err != nil {
				return err
			}
			ml.names[it.ID] = it.Name
		}
		ml.listed = true
	}
	for _, id := range need {
		if _, ok := ml.names[id]; ok {
			continue
		}
		// An id the listing lacks is still read, in case the listing
		// leaves something out.
		r, err := ml.c.Resources.Get(ctx, id)
		switch {
		case err == nil:
			ml.names[id] = r.Name
		case errors.Is(err, lk.ErrNotFound):
			ml.gone[id] = true
		default:
			return err
		}
	}
	return nil
}

// labelled reports whether m has a label the reader can draw.
func labelled(m *blocks.Mention) bool {
	l, ok := m.Label.Get()
	return ok && l != ""
}

// label gives the mentions of l their target's name as their label and
// returns how many it changed. written maps the mentions this call's
// Markdown wrote to their lines: each gets its target's current name, and
// one that names no resource fails the call. Any other mention of l was
// already on the page: it is filled in only when it has no label, and left
// alone when its target is gone.
func (ml *mentionLabeller) label(ctx context.Context, l blocks.List, written map[*blocks.Mention]int) (int, error) {
	ms := blocks.Mentions(l)
	if len(ms) == 0 {
		return 0, nil
	}
	// Only the mentions that will get a label need their target's name.
	var ids []string
	for _, m := range ms {
		if _, wrote := written[m]; wrote || !labelled(m) {
			ids = append(ids, m.ResourceID)
		}
	}
	if err := ml.resolve(ctx, ids); err != nil {
		return 0, err
	}
	fixed := 0
	for _, m := range ms {
		line, wrote := written[m]
		if !wrote && labelled(m) {
			continue
		}
		name, ok := ml.names[m.ResourceID]
		if !ok {
			if wrote {
				return 0, &markdown.SyntaxError{Line: line, Reason: fmt.Sprintf(
					"mention=%s names no resource in this project, so players would see nothing there. Hint: find the entry's id with search or list_resources, or remove the mention", m.ResourceID)}
			}
			continue
		}
		if cur, set := m.Label.Get(); !set || cur != name {
			m.Label = lk.Some(name)
			fixed++
		}
		m.Name = lk.Some(name)
	}
	return fixed, nil
}

// parse is markdown.FromMarkdown that labels the mentions of the result.
func (ml *mentionLabeller) parse(ctx context.Context, md string, opts markdown.FromOptions) (blocks.List, *markdown.Report, error) {
	written := map[*blocks.Mention]int{}
	opts.OnMention = func(m *blocks.Mention, line int) { written[m] = line }
	l, rep, err := markdown.FromMarkdown(md, opts)
	if err != nil {
		return nil, nil, err
	}
	if _, err := ml.label(ctx, l, written); err != nil {
		return nil, nil, err
	}
	return l, rep, nil
}

// replaceOptions adds mention labelling to ro, for markdown.Replace.
func (ml *mentionLabeller) replaceOptions(ctx context.Context, ro markdown.ReplaceOptions) markdown.ReplaceOptions {
	written := map[*blocks.Mention]int{}
	ro.OnMention = func(m *blocks.Mention, line int) { written[m] = line }
	ro.Prepare = func(content blocks.List) error {
		_, err := ml.label(ctx, content, written)
		return err
	}
	return ro
}
