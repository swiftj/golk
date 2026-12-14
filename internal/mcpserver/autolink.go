package mcpserver

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
)

// minLinkName is the shortest name or alias auto_link matches, in runes.
const minLinkName = 3

// linkTarget is one resource auto_link can link to.
type linkTarget struct {
	ID     string
	Name   string
	Hidden bool
}

// linkIndex maps each name and alias to the resources that carry it.
// Building it records names shared by several resources as ambiguous: they
// are never linked (DECISIONS.md D-025).
type linkIndex struct {
	byName    map[string][]linkTarget
	names     []string // linkable names, longest first
	ambiguous []string // sorted
}

func newLinkIndex(targets []linkTarget, aliases map[string][]string) *linkIndex {
	idx := &linkIndex{byName: map[string][]linkTarget{}}
	add := func(name string, t linkTarget) {
		name = strings.TrimSpace(name)
		if utf8.RuneCountInString(name) < minLinkName {
			return
		}
		for _, have := range idx.byName[name] {
			if have.ID == t.ID {
				return
			}
		}
		idx.byName[name] = append(idx.byName[name], t)
	}
	for _, t := range targets {
		add(t.Name, t)
		for _, a := range aliases[t.ID] {
			add(a, t)
		}
	}
	for name, ts := range idx.byName {
		if len(ts) > 1 {
			idx.ambiguous = append(idx.ambiguous, name)
			continue
		}
		idx.names = append(idx.names, name)
	}
	sort.Strings(idx.ambiguous)
	// Longest first so "Princess Bubblegum" wins over "Bubblegum"; ties in
	// a fixed order so a run is deterministic.
	sort.Slice(idx.names, func(i, j int) bool {
		a, b := idx.names[i], idx.names[j]
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
	return idx
}

// linkIndexFromList builds the index from listed resources.
func linkIndexFromList(items []lk.ResourceListItem) *linkIndex {
	ts := make([]linkTarget, 0, len(items))
	aliases := map[string][]string{}
	for _, it := range items {
		ts = append(ts, linkTarget{ID: it.ID, Name: it.Name, Hidden: it.IsHidden})
		aliases[it.ID] = it.Aliases
	}
	return newLinkIndex(ts, aliases)
}

// linkOptions controls autoLinkBlocks.
type linkOptions struct {
	// Self is the page's own resource; it is never linked.
	Self string
	// PageVisible is whether players can see the page. Hidden resources are
	// not linked from a visible page: the link would reveal them.
	PageVisible     bool
	EveryOccurrence bool
	IncludeHeadings bool
}

// madeLink is one mention auto_link made.
type madeLink struct {
	ResourceID string `json:"resource_id"`
	Name       string `json:"name"`
	Text       string `json:"text"`
	BlockID    string `json:"block_id,omitempty"`
}

// linkReport is what autoLinkBlocks did.
type linkReport struct {
	Links     []madeLink
	Ambiguous []string // ambiguous names found in the page's text
	Hidden    []string // hidden resources' names found on a visible page
	Formatted int      // occurrences skipped in bold, italic, ... runs
}

type linker struct {
	idx       *linkIndex
	opts      linkOptions
	linked    map[string]bool // resources linked or already mentioned
	rep       linkReport
	ambiguous map[string]bool
	hidden    map[string]bool
}

// autoLinkBlocks turns resource names and aliases in the plain text of l
// into mention runs, changing l in place. Only *blocks.Text runs without
// code, link or unmodelled fields are split; the page's text is unchanged.
func autoLinkBlocks(l blocks.List, idx *linkIndex, opts linkOptions) linkReport {
	k := &linker{idx: idx, opts: opts, linked: map[string]bool{}, ambiguous: map[string]bool{}, hidden: map[string]bool{}}
	if !opts.EveryOccurrence {
		k.collectMentions(l)
	}
	k.list(l)
	for n := range k.ambiguous {
		k.rep.Ambiguous = append(k.rep.Ambiguous, n)
	}
	for n := range k.hidden {
		k.rep.Hidden = append(k.rep.Hidden, n)
	}
	sort.Strings(k.rep.Ambiguous)
	sort.Strings(k.rep.Hidden)
	return k.rep
}

func (k *linker) collectMentions(l blocks.List) {
	blocks.Walk(l, func(_ string, n blocks.Node) bool {
		for _, r := range runsOf(n) {
			if m, ok := r.(*blocks.Mention); ok {
				k.linked[m.ResourceID] = true
			}
		}
		return true
	})
}

func runsOf(n blocks.Node) blocks.Runs {
	switch v := n.(type) {
	case *blocks.ParagraphBlock:
		return v.Content
	case *blocks.HeadingBlock:
		return v.Content
	case *blocks.TaskItemBlock:
		return v.Content
	}
	return nil
}

func (k *linker) list(l blocks.List) {
	for _, b := range l {
		switch v := b.(type) {
		case *blocks.ParagraphBlock:
			v.Content = k.runs(v.Content, v.ID)
		case *blocks.HeadingBlock:
			if k.opts.IncludeHeadings {
				v.Content = k.runs(v.Content, v.ID)
			}
		case *blocks.TaskItemBlock:
			v.Content = k.runs(v.Content, v.ID)
		case *blocks.InfoboxBlock:
			// Infobox properties are left alone.
		default:
			if ch, ok := blocks.Children(b); ok {
				k.list(ch)
			}
		}
	}
}

func (k *linker) runs(rs blocks.Runs, blockID string) blocks.Runs {
	var out blocks.Runs
	changed := false
	for _, r := range rs {
		t, ok := r.(*blocks.Text)
		if !ok || t.Code || t.Link.IsSet() || blocks.HasUnmodelled(t) {
			out = append(out, r)
			continue
		}
		parts := k.split(t, blockID)
		if len(parts) != 1 || parts[0] != r {
			changed = true
		}
		out = append(out, parts...)
	}
	if !changed {
		return rs
	}
	return out
}

func formatted(t *blocks.Text) bool {
	return t.Bold || t.Italic || t.Underline || t.Strike || t.Sub || t.Sup
}

// split returns t as runs, with each linkable name in it as a mention.
func (k *linker) split(t *blocks.Text, blockID string) blocks.Runs {
	var out blocks.Runs
	s := t.Text
	rest := 0 // start of the text not yet emitted
	for pos := 0; pos < len(s); {
		name, tgt, link := k.matchAt(s, pos)
		if name == "" {
			_, w := utf8.DecodeRuneInString(s[pos:])
			pos += w
			continue
		}
		end := pos + len(name)
		if !link {
			pos = end
			continue
		}
		if formatted(t) {
			k.rep.Formatted++
			pos = end
			continue
		}
		if pos > rest {
			out = append(out, textPiece(t, s[rest:pos]))
		}
		// The reader draws a mention's label and nothing else, so every
		// new mention has one (D-028). It is the text it replaces, the
		// entry's name or an alias, which keeps the page's wording.
		m := &blocks.Mention{ResourceID: tgt.ID, Label: lk.Some(name), Name: lk.Some(tgt.Name), Color: t.Color, Highlight: t.Highlight}
		out = append(out, m)
		k.linked[tgt.ID] = true
		k.rep.Links = append(k.rep.Links, madeLink{ResourceID: tgt.ID, Name: tgt.Name, Text: name, BlockID: blockID})
		rest, pos = end, end
	}
	if rest == 0 {
		return blocks.Runs{t}
	}
	if rest < len(s) {
		out = append(out, textPiece(t, s[rest:]))
	}
	return out
}

// textPiece is a copy of t (marks and all) with text s.
func textPiece(t *blocks.Text, s string) *blocks.Text {
	c := *t
	c.Text = s
	return &c
}

// matchAt finds the longest known name that starts at pos on a word
// boundary, or returns "". link is false for a name it must not link
// (ambiguous, hidden, the page itself, already linked): the caller skips
// the whole name, so a shorter name inside it is not linked instead.
func (k *linker) matchAt(s string, pos int) (name string, tgt linkTarget, link bool) {
	if pos > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:pos])
		if wordRune(r) {
			return "", linkTarget{}, false
		}
	}
	for _, amb := range k.idx.ambiguous {
		if boundedAt(s, pos, amb) && !k.longerLinkable(s, pos, amb) {
			k.ambiguous[amb] = true
			return amb, linkTarget{}, false
		}
	}
	for _, name := range k.idx.names {
		if !boundedAt(s, pos, name) {
			continue
		}
		tgt := k.idx.byName[name][0]
		switch {
		case tgt.ID == k.opts.Self:
		case tgt.Hidden && k.opts.PageVisible:
			k.hidden[tgt.Name] = true
		case k.linked[tgt.ID] && !k.opts.EveryOccurrence:
		default:
			return name, tgt, true
		}
		return name, tgt, false
	}
	return "", linkTarget{}, false
}

// longerLinkable reports whether a linkable name longer than amb also
// starts at pos: then it wins over the ambiguous one.
func (k *linker) longerLinkable(s string, pos int, amb string) bool {
	return slices.ContainsFunc(k.idx.names, func(n string) bool {
		return len(n) > len(amb) && boundedAt(s, pos, n)
	})
}

// boundedAt reports whether name occurs in s at pos and ends on a word
// boundary. The start boundary is checked by the caller.
func boundedAt(s string, pos int, name string) bool {
	if !strings.HasPrefix(s[pos:], name) {
		return false
	}
	end := pos + len(name)
	if end == len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[end:])
	return !wordRune(r)
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
