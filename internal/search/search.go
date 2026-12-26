// Package search finds the entries of a list that fit some words.
package search

import (
	"slices"
	"strings"
)

// words that say nothing about the topic.
var skip = strings.Fields("a an and are by do does for from how in is it of on or the to what which with")

// Words splits a text into lower case words, without the ones that say nothing.
func Words(text string) []string {
	return slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return strings.ContainsRune(" \t\n,;:?!.()\"'/", r)
	}), func(w string) bool { return slices.Contains(skip, w) })
}

// Find returns the positions of the texts with the most words of a query, best
// first. A word in the title of a text counts more.
func Find(query string, titles, texts []string) []int {
	words := Words(query)
	type hit struct{ i, found, score int }
	var hits []hit
	best := 0
	for i, text := range texts {
		h := hit{i: i}
		title, text := strings.ToLower(titles[i]), strings.ToLower(text)
		for _, w := range words {
			if len(w) > 3 {
				w = strings.TrimSuffix(w, "s")
			}
			switch {
			case strings.Contains(title, w):
				h.found++
				h.score += 2
			case strings.Contains(text, w):
				h.found++
				h.score++
			}
		}
		if h.found > 0 {
			hits = append(hits, h)
			best = max(best, h.found)
		}
	}
	hits = slices.DeleteFunc(hits, func(h hit) bool { return h.found < best })
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.i
	}
	return out
}
