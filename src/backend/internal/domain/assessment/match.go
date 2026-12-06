package assessment

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A quote is looked for in the loose form of a text (see loose), and what it matched is cut out of the text itself: the
// teacher reads the words of the work, not the model's copy of them.

const (
	minApprox = 30  // letters: a shorter quote must be found as it is
	maxEdits  = 15  // percent of a quote's letters that may differ from the text: a word dropped, an ending or a typo changed
	maxApprox = 600 // letters of a long quote compared letter by letter; the rest of it is not needed to place it
	skipEdits = 8   // a passage of the work a quote leaves out counts as this many edits, whatever its length
	maxSkips  = 3
)

// looseText is a text in loose form, with where each of its letters came from.
type looseText struct {
	orig        string
	letters     []rune
	str         string // the letters as a string, for exact search
	from, to    []int  // the bytes of orig each letter came from
	first, last []bool // the letter starts a word of orig, ends one
}

// match is the text of the work a quote was found as, and whether it differs from the quote.
type match struct {
	found       string
	approximate bool
}

func newLoose(s string) looseText {
	t := looseText{orig: s}
	inWord := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		l, ok := looseRune(r)
		if ok {
			t.letters = append(t.letters, l)
			t.from, t.to = append(t.from, i), append(t.to, i+size)
			t.first, t.last = append(t.first, !inWord), append(t.last, false)
		}
		if inWord = ok || unicode.IsMark(r); !inWord && len(t.last) > 0 {
			t.last[len(t.last)-1] = true
		}
		i += size
	}

	if len(t.last) > 0 {
		t.last[len(t.last)-1] = true
	}

	t.str = string(t.letters)
	return t
}

// cut is the text of the work that letters [start, end) came from, in whole words, with the brackets and quotation
// marks that open it and the marks that close it.
func (t looseText) cut(start, end int) string {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	from, to := t.from[start], t.to[end-1]
	for _, opening := range []func(rune) bool{word, func(r rune) bool { return strings.ContainsRune(`([{«"'“„`, r) }} {
		for n := 0; from > 0 && n < 40; n++ {
			r, size := utf8.DecodeLastRuneInString(t.orig[:from])
			if !opening(r) {
				break
			}
			from -= size
		}
	}

	for _, closing := range []func(rune) bool{word, func(r rune) bool { return strings.ContainsRune(`.!?;:)]}»"'”`, r) }} {
		for n := 0; to < len(t.orig) && n < 40; n++ {
			r, size := utf8.DecodeRuneInString(t.orig[to:])
			if !closing(r) {
				break
			}
			to += size
		}
	}

	return t.orig[from:to]
}

// find looks for a quote: as it is; for a long one the model may have ended freely, by its first 80 letters; for a long
// one copied with small changes or with passages of the work left out, by the closest parts of the text within maxEdits.
// It returns the text found, its parts joined with " … ", and whether it differs from the quote.
func (t looseText) find(q []rune) (match, bool) {
	if i := strings.Index(t.str, string(q)); i >= 0 {
		start := utf8.RuneCountInString(t.str[:i])
		return t.matched([]span{{start, start + len(q)}}, false), true
	}

	if len(q) > 120 {
		if i := strings.Index(t.str, string(q[:80])); i >= 0 {
			start := utf8.RuneCountInString(t.str[:i])
			return t.matched([]span{{start, start + 80}}, false), true
		}
	}

	if len(q) < minApprox {
		return match{}, false
	}

	q = q[:min(len(q), maxApprox)]
	parts, ok := closest(t, q, len(q)*maxEdits/100)
	if !ok {
		return match{}, false
	}

	return t.matched(parts, true), true
}

func (t looseText) matched(parts []span, approximate bool) match {
	cuts := make([]string, len(parts))
	for i, p := range parts {
		cuts[i] = t.cut(p.start, p.end)
	}

	return match{found: strings.Join(cuts, " … "), approximate: approximate}
}

// span is a part of a text, in letters.
type span struct{ start, end int }

// trail is how an alignment came to be: where it starts in the text and the passages of the text it skipped.
type trail struct {
	start int
	skips [maxSkips]span
}

// closest finds the parts of text nearest to p by edit distance (Sellers' algorithm), when they are within k edits:
// letters changed, missing or added, and up to maxSkips passages of the text left out between the parts. The parts start
// anywhere and keep the order of p; every letter of p is matched or counted as an edit, so a quote may leave text of the
// work out but not add any. Costs are in quarters of an edit. A passage left out costs a little less than skipEdits, so
// one of skipEdits letters or more is left out and a shorter one stays in the part, and a little less again between
// whole words: of equally near alignments the one that leaves whole words out is taken, then the first.
func closest(t looseText, p []rune, k int) ([]span, bool) {
	const far, edit, skip = math.MaxInt / 2, 4, 4*skipEdits - 2
	text := t.letters
	m, layers := len(p), min(maxSkips, edit*k/(skip-1))+1 // layer g: alignments with g passages left out
	cost, tr := make([][]int, layers), make([][]trail, layers)
	done, doneAt, doneTr := make([][]int, layers), make([][]int, layers), make([][]trail, layers) // the best p[:i] that ended earlier: where a skip starts
	for g := range layers {
		cost[g], tr[g], done[g], doneAt[g], doneTr[g] = make([]int, m+1), make([]trail, m+1), make([]int, m+1), make([]int, m+1), make([]trail, m+1)
		for i := range cost[g] {
			cost[g][i], done[g][i] = far, far
			if g == 0 {
				cost[g][i] = edit * i
			}
		}
	}

	best, bestSkips, bestEnd := edit*k+1, 0, -1
	var bestTr trail
	for j, c := range text {
		for g := range layers {
			cg, tg := cost[g], tr[g]
			diag, diagTr := cg[0], tg[0]
			cg[0] = far
			if g == 0 {
				cg[0], tg[0] = 0, trail{start: j + 1} // a quote may start at any letter
			}
			for i := 1; i <= m; i++ {
				up, upTr := cg[i], tg[i]
				d, dt := diag, diagTr
				if p[i-1] != c {
					d += edit
				}
				if v := cg[i-1] + edit; v < d {
					d, dt = v, tg[i-1]
				}
				if v := up + edit; v < d {
					d, dt = v, upTr
				}
				if g > 0 && i < m {
					v := done[g-1][i] + skip // text from where p[:i] ended up to here is left out
					if e := doneAt[g-1][i]; e > 0 && t.last[e-1] && j+1 < len(text) && t.first[j+1] {
						v--
					}
					if v < d {
						d, dt = v, doneTr[g-1][i]
						dt.skips[g-1] = span{doneAt[g-1][i], j + 1}
					}
				}
				diag, diagTr = up, upTr
				cg[i], tg[i] = d, dt
			}
			if cg[m] < best {
				best, bestSkips, bestEnd, bestTr = cg[m], g, j+1, tg[m]
			}
		}
		for g := range layers - 1 {
			for i := 1; i < m; i++ {
				if cost[g][i] < done[g][i] {
					done[g][i], doneAt[g][i], doneTr[g][i] = cost[g][i], j+1, tr[g][i]
				}
			}
		}
	}

	if bestEnd < 0 {
		return nil, false
	}

	parts := bestTr.parts(bestSkips, bestEnd)
	return parts, len(parts) > 0
}

// parts are the parts of the text an alignment ending at end matched, between the passages it left out.
func (tr trail) parts(skips, end int) []span {
	var out []span
	start := tr.start
	for _, s := range tr.skips[:skips] {
		if s.start > start {
			out = append(out, span{start, s.start})
		}
		start = s.end
	}

	if end > start {
		out = append(out, span{start, end})
	}

	return out
}

// findIn finds a quote in one of the texts and marks the evidence with what was found.
func findIn(e *Evidence, texts ...looseText) bool {
	q := []rune(loose(e.Quote))
	if len(q) < minQuote {
		return false
	}

	for _, t := range texts {
		if m, ok := t.find(q); ok {
			e.Verified, e.Found, e.Approximate = true, m.found, m.approximate
			return true
		}
	}

	return false
}
