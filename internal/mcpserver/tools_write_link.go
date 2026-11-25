package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/swiftj/golk/lk"
)

// maxLinkTargets caps auto_link's targets list.
const maxLinkTargets = 50

// AutoLinkIn is auto_link's input.
type AutoLinkIn struct {
	ProjectArg
	DryRunArg
	ResourceID      string   `json:"resource_id" jsonschema:"the resource (wiki entry) whose page to link"`
	DocumentID      string   `json:"document_id,omitempty" jsonschema:"the page document; omit for the resource's first page"`
	Targets         []string `json:"targets,omitempty" jsonschema:"only link to these resource ids (at most 50); omit to link any entry in the project"`
	EveryOccurrence bool     `json:"every_occurrence,omitempty" jsonschema:"link every occurrence; by default only the first, and not at all when the page already mentions the entry"`
	IncludeHeadings bool     `json:"include_headings,omitempty" jsonschema:"also link names in headings"`
}

// AutoLinkOut is auto_link's output.
type AutoLinkOut struct {
	ResourceID string `json:"resource_id"`
	DocumentID string `json:"document_id"`
	// Version is the page's new version (with dry_run or no links, its current one).
	Version   string     `json:"version"`
	Links     []madeLink `json:"links"`
	Ambiguous []string   `json:"ambiguous,omitempty"`
	Hidden    []string   `json:"hidden,omitempty"`
	Formatted int        `json:"skipped_formatted,omitempty"`
	DryRun    bool       `json:"dry_run,omitempty"`
}

func (s *server) autoLink(ctx context.Context, c *lk.Client, in AutoLinkIn) (toolResult[AutoLinkOut], error) {
	var zero toolResult[AutoLinkOut]
	if len(in.Targets) > maxLinkTargets {
		return zero, fmt.Errorf("targets has %d ids; at most %d. Hint: omit targets to link any entry", len(in.Targets), maxLinkTargets)
	}
	r, err := c.Resources.Get(ctx, in.ResourceID)
	if err != nil {
		return zero, err
	}
	d, err := pageDoc(r, in.DocumentID)
	if err != nil {
		return zero, err
	}
	ref := lk.DocRef{ResourceID: r.ID, DocumentID: d.ID}
	page, err := c.Documents.GetBlocks(ctx, ref)
	if err != nil {
		return zero, err
	}
	idx, err := s.linkTargets(ctx, c, in.Targets)
	if err != nil {
		return zero, err
	}
	visible := !r.IsHidden && !d.IsHidden
	rep := autoLinkBlocks(page.Blocks, idx, linkOptions{Self: r.ID, PageVisible: visible,
		EveryOccurrence: in.EveryOccurrence, IncludeHeadings: in.IncludeHeadings})
	out := AutoLinkOut{ResourceID: r.ID, DocumentID: d.ID, Version: page.Version, Links: rep.Links,
		Ambiguous: rep.Ambiguous, Hidden: rep.Hidden, Formatted: rep.Formatted, DryRun: in.DryRun}
	if out.Links == nil {
		out.Links = []madeLink{}
	}
	where := fmt.Sprintf("page %q (document %s of %q)", d.Name, d.ID, r.Name)
	if len(rep.Links) == 0 {
		return toolResult[AutoLinkOut]{out: out, text: fmt.Sprintf("Nothing to link on %s; nothing was written.%s", where, linkNotes(rep))}, nil
	}
	if in.DryRun {
		return toolResult[AutoLinkOut]{out: out, text: fmt.Sprintf("Dry run: would add %d link(s) to %s (version %s): %s.%s Nothing was written.",
			len(rep.Links), where, page.Version, linkList(rep.Links), linkNotes(rep))}, nil
	}
	// Mentions add no text, but the page is checked like any other write
	// to visible content (X-GUARD-04).
	if visible {
		if err := s.check(map[string]any{"blocks": page.Blocks}); err != nil {
			return zero, err
		}
	}
	db, err := c.Documents.ReplaceBlocks(ctx, ref, page.Blocks, lk.IfMatch(page.Version))
	if errors.Is(err, lk.ErrVersionMismatch) {
		return zero, fmt.Errorf("%s changed while auto_link was working; nothing was written. Hint: run auto_link again", where)
	}
	if err != nil {
		return zero, err
	}
	out.Version = db.Version
	return toolResult[AutoLinkOut]{out: out, text: fmt.Sprintf("Added %d link(s) to %s: %s.%s New version %s.",
		len(rep.Links), where, linkList(rep.Links), linkNotes(rep), db.Version)}, nil
}

// linkTargets builds the name index: from the given resource ids, or from
// every resource in the project.
func (s *server) linkTargets(ctx context.Context, c *lk.Client, ids []string) (*linkIndex, error) {
	if len(ids) > 0 {
		ts := make([]linkTarget, 0, len(ids))
		aliases := map[string][]string{}
		for _, id := range ids {
			r, err := c.Resources.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			ts = append(ts, linkTarget{ID: r.ID, Name: r.Name, Hidden: r.IsHidden})
			aliases[r.ID] = r.Aliases
		}
		return newLinkIndex(ts, aliases), nil
	}
	var items []lk.ResourceListItem
	for it, err := range c.Resources.All(ctx, lk.ResourceListParams{Limit: 100}) {
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return linkIndexFromList(items), nil
}

func linkList(ls []madeLink) string {
	parts := make([]string, len(ls))
	for i, l := range ls {
		parts[i] = fmt.Sprintf("%q -> %s (%s)", l.Text, l.Name, l.ResourceID)
		if l.BlockID != "" {
			parts[i] += " in block " + l.BlockID
		}
	}
	return strings.Join(parts, "; ")
}

// linkNotes lists what was found but deliberately not linked.
func linkNotes(rep linkReport) string {
	var b strings.Builder
	if len(rep.Ambiguous) > 0 {
		fmt.Fprintf(&b, " Not linked, because more than one entry has the name: %s.", strings.Join(rep.Ambiguous, ", "))
	}
	if len(rep.Hidden) > 0 {
		fmt.Fprintf(&b, " Not linked, because the entry is hidden and this page is visible to players: %s.", strings.Join(rep.Hidden, ", "))
	}
	if rep.Formatted > 0 {
		fmt.Fprintf(&b, " Skipped %d name(s) in bold, italic or other formatted text (a link can't keep that formatting); link those by hand if wanted.", rep.Formatted)
	}
	return b.String()
}
