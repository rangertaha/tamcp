// Package ner finds names, amounts and dates in English text with rules and
// lists of known names. It doesn't understand the text: a name that isn't in a
// list is found by the words around it, like a title before it or "Inc." after
// it, and is missed without them.
package ner

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Labels, in the order they are documented.
const (
	Person       = "PERSON"
	Organization = "ORGANIZATION"
	Location     = "LOCATION"
	Ticker       = "TICKER"
	Money        = "MONEY"
	Percent      = "PERCENT"
	Date         = "DATE"
)

// Labels lists every label Find can return.
var Labels = []string{Person, Organization, Location, Ticker, Money, Percent, Date}

// Entity is one name, amount or date. Start and End count characters, not
// bytes, and End is the character after the last one.
type Entity struct {
	Text  string `json:"text"`
	Label string `json:"label"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

const (
	month  = `(?:Jan(?:uary|\.)?|Feb(?:ruary|\.)?|Mar(?:ch|\.)?|Apr(?:il|\.)?|May|Jun(?:e|\.)?|Jul(?:y|\.)?|Aug(?:ust|\.)?|Sept?(?:ember|\.)?|Oct(?:ober|\.)?|Nov(?:ember|\.)?|Dec(?:ember|\.)?)`
	number = `\d+(?:,\d{3})*(?:\.\d+)?`
	scale  = `(?:\s?(?:thousand|million|billion|trillion|bn|mn|tn|[KkMmBbTt])\b)?`
)

// The first pattern that matches a place wins.
var patterns = []struct {
	label string
	re    *regexp.Regexp
}{
	{Date, regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)},
	{Date, regexp.MustCompile(`\b\d{1,2}/\d{1,2}/(?:\d{4}|\d{2})\b`)},
	{Date, regexp.MustCompile(`\b` + month + `\s\d{1,2}(?:st|nd|rd|th)?(?:,?\s\d{4})?\b`)},
	{Date, regexp.MustCompile(`\b\d{1,2}(?:st|nd|rd|th)?\s` + month + `(?:,?\s\d{4}\b)?`)},
	{Date, regexp.MustCompile(`\b` + month + `\s\d{4}\b`)},
	{Date, regexp.MustCompile(`\bQ[1-4](?:\s(?:FY)?\d{4})?\b`)},
	{Date, regexp.MustCompile(`\b(?:Mon|Tues|Wednes|Thurs|Fri|Satur|Sun)day\b`)},
	{Date, regexp.MustCompile(`\b(?:January|February|April|June|July|August|September|October|November|December)\b`)},
	{Date, regexp.MustCompile(`(?i)\b(?:today|yesterday|tomorrow|(?:last|next|this)\s(?:week|month|quarter|year))\b`)},
	{Percent, regexp.MustCompile(`[-+]?\b` + number + `\s?(?:%|percent\b|per\scent\b)`)},
	{Money, regexp.MustCompile(`(?:\b(?:US|C|A|HK))?[$€£¥]\s?` + number + scale)},
	{Money, regexp.MustCompile(`\b(?:USD|EUR|GBP|JPY|CHF|CAD|AUD|CNY)\s?` + number + scale)},
	{Money, regexp.MustCompile(`\b` + number + scale + `\s(?:U\.S\.\s)?(?:dollars|euros|pounds|yen|yuan|francs|USD|EUR|GBP|JPY|CHF|CAD|AUD|CNY)\b`)},
}

var (
	cashtag  = regexp.MustCompile(`\$([A-Z]{1,5}(?:\.[A-Z])?)\b`)
	exchange = regexp.MustCompile(`\b(?:NASDAQ|Nasdaq|NYSE|NYSE American|AMEX|LSE|TSX|OTC|OTCMKTS)\s?:\s?([A-Z]{1,5}(?:\.[A-Z])?)\b`)
	words    = regexp.MustCompile(`(?:[A-Z]\.){2,}|[\p{L}\d]+(?:['’\-][\p{L}\d]+)*`)
)

type word struct {
	text       string // without a possessive 's
	start, end int
	first      bool // starts a sentence
	used       bool
}

type span struct {
	label      string
	start, end int
}

// Find returns the entities of the text in the order they appear. They don't
// overlap.
func Find(text string) []Entity {
	f := finder{text: text}
	f.amounts()
	f.split()
	f.known()
	f.guess()
	f.repeats()

	sort.Slice(f.spans, func(i, j int) bool { return f.spans[i].start < f.spans[j].start })
	out := make([]Entity, 0, len(f.spans))
	at, chars := 0, 0
	for _, s := range f.spans {
		chars += utf8.RuneCountInString(text[at:s.start])
		at = s.start
		n := utf8.RuneCountInString(text[s.start:s.end])
		out = append(out, Entity{Text: text[s.start:s.end], Label: s.label, Start: chars, End: chars + n})
	}
	return out
}

type finder struct {
	text  string
	words []word
	spans []span
}

func (f *finder) free(start, end int) bool {
	for _, s := range f.spans {
		if start < s.end && s.start < end {
			return false
		}
	}
	return true
}

func (f *finder) add(label string, start, end int) {
	if f.free(start, end) {
		f.spans = append(f.spans, span{label, start, end})
	}
}

// amounts finds what a pattern can describe.
func (f *finder) amounts() {
	for _, re := range []*regexp.Regexp{cashtag, exchange} {
		for _, m := range re.FindAllStringSubmatchIndex(f.text, -1) {
			f.add(Ticker, m[2], m[3])
		}
	}
	for _, p := range patterns {
		for _, m := range p.re.FindAllStringIndex(f.text, -1) {
			f.add(p.label, m[0], m[1])
		}
	}
}

func (f *finder) split() {
	last := 0
	for _, m := range words.FindAllStringIndex(f.text, -1) {
		w := word{text: f.text[m[0]:m[1]], start: m[0], end: m[1]}
		for _, s := range []string{"'s", "’s"} {
			// McDonald's and Moody's are written like this
			if strings.HasSuffix(w.text, s) && !organizations[strings.ReplaceAll(w.text, "’", "'")] {
				w.text = strings.TrimSuffix(w.text, s)
				w.end -= len(s)
			}
		}
		gap := f.text[last:m[0]]
		w.first = len(f.words) == 0 || strings.ContainsAny(gap, "!?\n") ||
			strings.Contains(gap, ".") && !f.abbreviation()
		w.used = !f.free(w.start, w.end)
		f.words = append(f.words, w)
		last = m[1]
	}
}

// abbreviation says if the last word is one that ends with a dot inside a
// sentence, like Mr. or J.
func (f *finder) abbreviation() bool {
	t := f.words[len(f.words)-1].text
	return len(t) == 1 || t == "Mr" || t == "Mrs" || t == "Ms" || t == "Dr" || t == "Prof" || t == "Sen" ||
		t == "Rep" || t == "Gov" || t == "St" || t == "Jr"
}

// gap is the text between word i and the one after it.
func (f *finder) gap(i int) string {
	if i+1 >= len(f.words) {
		return ""
	}
	return f.text[f.words[i].end:f.words[i+1].start]
}

// joined says if word i and the next one can be in one name.
func (f *finder) joined(i int) bool {
	if i+1 >= len(f.words) || f.words[i+1].used {
		return false
	}
	g := f.gap(i)
	if g == " " || g == " & " || g == "&" {
		return true
	}
	return g == ". " && !f.words[i+1].first
}

func (f *finder) take(label string, i, j int) {
	end := f.words[j].end
	if j > i || label == Organization {
		// the dot of Inc.
		if orgSuffixes[f.words[j].text] && len(f.words[j].text) <= 4 && strings.HasPrefix(f.text[end:], ".") {
			end++
		}
	}
	f.add(label, f.words[i].start, end)
	for ; i <= j; i++ {
		f.words[i].used = true
	}
}

func upper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

// phrase is the text of words i to j as the lists write it.
func (f *finder) phrase(i, j int) string {
	s := strings.ReplaceAll(f.text[f.words[i].start:f.words[j].end], "’", "'")
	return strings.Join(strings.Fields(s), " ")
}

// longest finds the longest phrase from word i that is in one of the lists. It
// returns the last word of it, or -1.
func (f *finder) longest(i int, lists ...map[string]bool) int {
	for j := min(i+4, len(f.words)-1); j >= i; j-- {
		whole := true
		for k := i; k < j; k++ {
			g := f.gap(k)
			whole = whole && !f.words[k+1].used && (g == " " || g == " & " || g == "&")
		}
		if !whole {
			continue
		}
		p := f.phrase(i, j)
		for _, l := range lists {
			if l[p] {
				return j
			}
		}
	}
	return -1
}

// known finds the names in the lists.
func (f *finder) known() {
	for i := 0; i < len(f.words); i++ {
		w := f.words[i]
		if w.used || !upper(w.text) && !unicode.IsDigit(rune(w.text[0])) && w.text != "eBay" {
			continue
		}
		org, loc := f.longest(i, organizations), f.longest(i, locations)
		if org < 0 && ambiguous[w.text] && !w.first {
			org = i
		}
		switch {
		case org < 0 && loc < 0:
			continue
		case org >= loc:
			if f.partOfPerson(i, org) {
				continue
			}
			for org < len(f.words)-1 && f.suffix(org+1) {
				org++
			}
			f.take(Organization, i, org)
			i = org
		default:
			// Boston Properties Inc. isn't a place, and Paris Hilton isn't one
			if end := f.run(i); end > loc && (f.endsLikeOrg(loc+1, end)) || f.partOfPerson(i, loc) {
				continue
			}
			f.take(Location, i, loc)
			i = loc
		}
	}
}

// partOfPerson says if words i to j are the surname after a first name, like
// Henry Ford or Jack London.
func (f *finder) partOfPerson(i, j int) bool {
	return i == j && i > 0 && !f.words[i-1].used && f.gap(i-1) == " " && firstNames[f.words[i-1].text]
}

func (f *finder) suffix(i int) bool {
	g := f.gap(i - 1)
	return !f.words[i].used && (g == " " || g == ", ") && orgSuffixes[f.words[i].text] &&
		(g == " " || len(f.words[i].text) <= 4)
}

func (f *finder) endsLikeOrg(i, j int) bool {
	for ; i <= j; i++ {
		if orgSuffixes[f.words[i].text] {
			return true
		}
	}
	return false
}

// name says if a word can be part of a name.
func (f *finder) name(i int) bool {
	w := f.words[i]
	return !w.used && upper(w.text) && !notNames[w.text] && f.longest(i, titles) < 0
}

// run returns the last word of the capitalized words that start at i.
func (f *finder) run(i int) int {
	j := i
	for f.joined(j) && f.name(j+1) {
		j++
	}
	return j
}

// guess finds names by the words in them and around them.
func (f *finder) guess() {
	afterTitle := false
	for i := 0; i < len(f.words); i++ {
		if f.words[i].used {
			afterTitle = false
			continue
		}
		if t := f.longest(i, titles); t >= 0 {
			g := f.gap(t)
			afterTitle = g == " " || g == ". " || g == ", " && !upper(f.words[i].text)
			i = t
			continue
		}
		if !f.name(i) {
			afterTitle = false
			continue
		}
		j := f.run(i)
		switch {
		case orgOf[f.words[j].text] && f.of(j):
			// Department of Justice
			end := f.run(j + 2)
			f.take(Organization, i, end)
			j = end
		case j > i && orgSuffixes[f.words[j].text]:
			f.take(Organization, i, j)
		case j+1 < len(f.words) && f.gap(j) == ", " && f.suffix(j+1):
			f.take(Organization, i, j+1)
			j++
		case afterTitle && j-i < 4:
			f.take(Person, i, j)
		case j > i && j-i < 4 && firstNames[f.words[i].text]:
			f.take(Person, i, j)
		case j > i && j-i < 4 && f.titleAfter(j):
			f.take(Person, i, j)
		}
		afterTitle = false
		i = j
	}
}

func (f *finder) of(j int) bool {
	return j+2 < len(f.words) && f.words[j+1].text == "of" && f.gap(j) == " " && f.gap(j+1) == " " &&
		!f.words[j+2].used && upper(f.words[j+2].text) && !notNames[f.words[j+2].text]
}

// titleAfter says if the name that ends at j is followed by a title, like
// "Jane Roe, chief economist" or "Jane Roe, the CEO".
func (f *finder) titleAfter(j int) bool {
	if f.gap(j) != ", " {
		return false
	}
	k := j + 1
	if t := f.words[k].text; (t == "the" || t == "a" || t == "its") && k+1 < len(f.words) {
		k++
	}
	return f.longest(k, titles) >= 0
}

// repeats finds the surname or the short name of what was found with its full
// name, like Cook after Tim Cook.
func (f *finder) repeats() {
	short := map[string]string{}
	for _, s := range f.spans {
		if s.label != Person && s.label != Organization {
			continue
		}
		parts := strings.Fields(f.text[s.start:s.end])
		if len(parts) < 2 {
			short[parts[0]] = s.label
		} else if s.label == Person {
			short[parts[len(parts)-1]] = Person
		} else if len(parts) == 2 && orgSuffixes[strings.Trim(parts[1], ".,")] {
			short[strings.Trim(parts[0], ",")] = Organization
		}
	}
	for i := range f.words {
		w := f.words[i]
		if l := short[w.text]; l != "" && !w.used && !notNames[w.text] && !(w.first && ambiguous[w.text]) {
			f.take(l, i, i)
		}
	}
}
