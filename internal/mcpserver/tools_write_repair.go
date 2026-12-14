package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
)

// Pages one repair_mentions call checks with all, by default and at most.
// A page costs one read, so a whole project is done in several calls.
const (
	repairPagesDefault = 100
	repairPagesMax     = 300
)

// RepairMentionsIn is repair_mentions' input.
type RepairMentionsIn struct {
	ProjectArg
	DryRunArg
	ResourceID string `json:"resource_id,omitempty" jsonschema:"repair the pages of this one resource (wiki entry); not with all"`
	All        bool   `json:"all,omitempty" jsonschema:"repair every page in the project, hidden ones included; a dry run unless confirm is true"`
	Confirm    bool   `json:"confirm,omitempty" jsonschema:"with all: true writes the repairs; without it all only reports what it would fix"`
	After      string `json:"after,omitempty" jsonschema:"with all: continue after this resource id, the next_after of the previous call"`
	Limit      int    `json:"limit,omitempty" jsonschema:"with all: how many pages to check in this call; default 100, at most 300"`
}

// RepairedPage is what repair_mentions found on one page.
type RepairedPage struct {
	ResourceID   string `json:"resource_id"`
	ResourceName string `json:"resource_name"`
	DocumentID   string `json:"document_id"`
	DocumentName string `json:"document_name"`
	Hidden       bool   `json:"hidden,omitempty"`
	// Fixed is how many mentions got a label (with dry_run, would get one).
	Fixed int `json:"fixed"`
	// Unresolved are the ids of unlabelled mentions whose target is gone.
	Unresolved []string `json:"unresolved,omitempty"`
	// Version is the page's version after the repair.
	Version string `json:"version,omitempty"`
	// Problem says why a page that needed a repair was not written.
	Problem string `json:"problem,omitempty"`
}

// RepairMentionsOut is repair_mentions' output. Pages lists only the pages
// with something to report.
type RepairMentionsOut struct {
	Pages        []RepairedPage `json:"pages"`
	PagesChecked int            `json:"pages_checked"`
	Fixed        int            `json:"fixed"`
	// NextAfter, when set, is the after to pass to check the rest.
	NextAfter string `json:"next_after,omitempty"`
	DryRun    bool   `json:"dry_run,omitempty"`
}

// repairDoc is one page to repair.
type repairDoc struct {
	resID, resName string
	docID, docName string
	hidden         bool
	// docKnown is false when only the resource's hidden flag is known: a
	// listing of resources doesn't say which documents are hidden.
	docKnown bool
}

func (s *server) repairMentions(ctx context.Context, c *lk.Client, in RepairMentionsIn) (toolResult[RepairMentionsOut], error) {
	var zero toolResult[RepairMentionsOut]
	if (in.ResourceID != "") == in.All {
		return zero, errors.New("give resource_id for one entry, or all: true for the whole project")
	}
	if !in.All && (in.Confirm || in.After != "" || in.Limit != 0) {
		return zero, errors.New("confirm, after and limit only apply with all: true")
	}
	if in.Limit < 0 || in.Limit > repairPagesMax {
		return zero, fmt.Errorf("limit is 1 to %d pages", repairPagesMax)
	}
	// The whole project is only written when the caller confirms it.
	dry := in.DryRun || in.All && !in.Confirm
	out := RepairMentionsOut{Pages: []RepairedPage{}, DryRun: dry}
	ml := newMentionLabeller(c)

	var docs []repairDoc
	if in.All {
		limit := in.Limit
		if limit == 0 {
			limit = repairPagesDefault
		}
		started := in.After == ""
		last := ""
		for it, err := range c.Resources.All(ctx, lk.ResourceListParams{Limit: 100}) {
			if err != nil {
				return zero, err
			}
			ml.names[it.ID] = it.Name
			if !started {
				started = it.ID == in.After
				continue
			}
			if out.NextAfter != "" {
				continue // still learning names
			}
			var pages []repairDoc
			for _, d := range it.Documents {
				if d.Type == lk.DocumentPage {
					pages = append(pages, repairDoc{it.ID, it.Name, d.ID, d.Name, it.IsHidden, false})
				}
			}
			if len(docs) > 0 && len(docs)+len(pages) > limit {
				out.NextAfter = last
				continue
			}
			docs = append(docs, pages...)
			last = it.ID
		}
		if !started {
			return zero, fmt.Errorf("after names no resource in this project: %s", in.After)
		}
		ml.listed = true
	} else {
		r, err := c.Resources.Get(ctx, in.ResourceID)
		if err != nil {
			return zero, err
		}
		for _, d := range r.Documents {
			if d.Type == lk.DocumentPage {
				docs = append(docs, repairDoc{r.ID, r.Name, d.ID, d.Name, r.IsHidden || d.IsHidden, true})
			}
		}
	}

	var lines []string
	problems := 0
	for _, d := range docs {
		p, err := s.repairPage(ctx, c, ml, d, dry)
		if err != nil {
			if !in.All {
				return zero, err
			}
			p.Problem = err.Error()
		}
		out.PagesChecked++
		if p.Fixed == 0 && len(p.Unresolved) == 0 && p.Problem == "" {
			continue
		}
		if p.Problem == "" {
			out.Fixed += p.Fixed
		} else {
			problems++
		}
		out.Pages = append(out.Pages, p)
		lines = append(lines, repairLine(p, dry))
	}

	var b strings.Builder
	verb := "Labelled"
	if dry {
		verb = "Dry run: would label"
	}
	fmt.Fprintf(&b, "%s %d mention(s) on %d of %d page(s) checked.", verb, out.Fixed, len(out.Pages)-problems, out.PagesChecked)
	if problems > 0 {
		fmt.Fprintf(&b, " %d page(s) were not written; see below.", problems)
	}
	if len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n"))
	}
	if out.NextAfter != "" {
		fmt.Fprintf(&b, "\nMore pages remain: call again with after %q.", out.NextAfter)
	}
	switch {
	case in.All && !in.Confirm && !in.DryRun:
		b.WriteString("\nNothing was written: with all, pass confirm: true to write.")
	case dry:
		b.WriteString("\nNothing was written.")
	}
	return toolResult[RepairMentionsOut]{out: out, text: b.String()}, nil
}

func repairLine(p RepairedPage, dry bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %q, page %q (%s/%s)", p.ResourceName, p.DocumentName, p.ResourceID, p.DocumentID)
	if p.Hidden {
		b.WriteString(", hidden")
	}
	switch {
	case p.Problem != "":
		fmt.Fprintf(&b, ": not written, %s", p.Problem)
	case dry:
		fmt.Fprintf(&b, ": %d to label", p.Fixed)
	default:
		fmt.Fprintf(&b, ": labelled %d", p.Fixed)
		if p.Version != "" {
			fmt.Fprintf(&b, ", new version %s", p.Version)
		}
	}
	if len(p.Unresolved) > 0 {
		fmt.Fprintf(&b, "; target gone for mention id(s) %s", strings.Join(p.Unresolved, ", "))
	}
	return b.String()
}

// repairPage labels the unlabelled mentions of one page. It changes only
// those mentions' label and name: every block is written back as read. It
// writes with If-Match and reads the page again once if it changed
// meanwhile. An error is a failure of the page; p says what was found.
func (s *server) repairPage(ctx context.Context, c *lk.Client, ml *mentionLabeller, d repairDoc, dry bool) (RepairedPage, error) {
	p := RepairedPage{ResourceID: d.resID, ResourceName: d.resName, DocumentID: d.docID, DocumentName: d.docName, Hidden: d.hidden}
	ref := lk.DocRef{ResourceID: d.resID, DocumentID: d.docID}
	for attempt := 0; ; attempt++ {
		page, err := c.Documents.GetBlocks(ctx, ref)
		if err != nil {
			return p, err
		}
		var bare []*blocks.Mention
		var ids []string
		for _, m := range blocks.Mentions(page.Blocks) {
			if !labelled(m) {
				bare = append(bare, m)
				ids = append(ids, m.ResourceID)
			}
		}
		if len(bare) == 0 {
			return p, nil
		}
		if err := ml.resolve(ctx, ids); err != nil {
			return p, err
		}
		p.Fixed, p.Unresolved = 0, nil
		gone := map[string]bool{}
		for _, m := range bare {
			name, ok := ml.names[m.ResourceID]
			if !ok {
				gone[m.ResourceID] = true
				continue
			}
			m.Label, m.Name = lk.Some(name), lk.Some(name)
			p.Fixed++
		}
		for id := range gone {
			p.Unresolved = append(p.Unresolved, id)
		}
		sort.Strings(p.Unresolved)
		if p.Fixed == 0 || dry {
			return p, nil
		}
		// A label is text players read, so a visible page is checked like
		// any other write (X-GUARD-04).
		if !d.hidden && !d.docKnown {
			r, err := c.Resources.Get(ctx, d.resID)
			if err != nil {
				return p, err
			}
			for _, rd := range r.Documents {
				if rd.ID == d.docID {
					d.hidden = r.IsHidden || rd.IsHidden
				}
			}
			d.docKnown, p.Hidden = true, d.hidden
		}
		if !d.hidden {
			if err := s.check(map[string]any{"blocks": page.Blocks}); err != nil {
				return p, err
			}
		}
		db, err := c.Documents.ReplaceBlocks(ctx, ref, page.Blocks, lk.IfMatch(page.Version))
		if errors.Is(err, lk.ErrVersionMismatch) {
			if attempt == 0 {
				continue
			}
			return p, errors.New("the page changed twice while it was being repaired. Hint: run repair_mentions on it again")
		}
		if err != nil {
			return p, err
		}
		p.Version = db.Version
		return p, nil
	}
}
