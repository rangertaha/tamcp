package analysis

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/kljensen/snowball/english"
)

var stopWords = strings.Fields(`a about after again all also am an and any are as at be because been before
being between both but by can could did do does doing down during each few for from further had has
have having he her here hers him his how i if in into is it its itself just me more most my no nor
not now of off on once only or other our out over own same she should so some such than that the
their them then there these they this those through to too under until up very was we were what when
where which while who whom why will with would you your`)

// lexicon has the stems of finance words with their weight, 2 is strong.
var lexicon = map[string]float64{}

const (
	positiveWords = `accelerate achieve advance approval approve beat benefit best boost breakthrough
bullish climb confident deliver efficient exceed expand expansion favorable gain grow growth
improve improvement increase innovative jump lead momentum opportunity optimistic outpace
outperform profit profitable progress promising rally rebound recover recovery resilient rise robust
solid stable strength strengthen strong success successful surpass top upbeat upgrade upside win`
	strongPositive = `blockbuster booming record skyrocket soar stellar surge`
	negativeWords  = `adverse allegation bearish breach challenge complaint concern cut
decline decrease deficit delay disappoint disappointing disappointment dispute doubt downgrade drag drop fail failure
fall fear fine halt headwind hurt impairment investigation lag
lawsuit layoff litigation lose loss miss negative penalty pessimistic plunge pressure probe problem
recall recession risk sink slide slow slowdown slump struggle suffer tumble uncertain uncertainty
underperform unfavorable violation volatile warn warning weak weaken weakness worry worse worst`
	strongNegative = `bankrupt bankruptcy collapse crash crisis default fraud insolvency
insolvent plummet scandal`
)

var (
	negations = strings.Fields(`not no never without neither nor cannot isn't wasn't don't
doesn't didn't won't aren't can't hasn't haven't couldn't`)
	stronger = strings.Fields("very sharply significantly strongly extremely highly")
	weaker   = strings.Fields("slightly somewhat modestly marginally partly")
	// irregular forms that the stemmer doesn't know
	irregular = map[string]string{
		"fell": "fall", "fallen": "fall", "rose": "rise", "risen": "rise", "grew": "grow", "grown": "grow",
		"lost": "lose", "won": "win", "led": "lead", "sank": "sink", "sunk": "sink",
	}
)

func stem(w string) string {
	if s, ok := irregular[w]; ok {
		w = s
	}
	return english.Stem(w, true)
}

// words in lower case. Apostrophes, and points inside numbers, are kept.
func words(s string) []string {
	c := []rune(strings.ReplaceAll(strings.ToLower(s), "\u2019", "'"))
	at := func(i int) rune {
		if i < 0 || i >= len(c) {
			return ' '
		}
		return c[i]
	}
	out, start := []string{}, -1
	for i := range len(c) + 1 {
		x, inside := at(i), false
		switch x {
		case '\'':
			inside = unicode.IsLetter(at(i-1)) && unicode.IsLetter(at(i+1))
		case '.', ',':
			inside = digit(at(i-1)) && digit(at(i+1))
		default:
			inside = unicode.IsLetter(x) || unicode.IsNumber(x)
		}
		if inside && start < 0 {
			start = i
		}
		if !inside && start >= 0 {
			out, start = append(out, string(c[start:i])), -1
		}
	}
	return out
}

func keywords(s string) []string {
	return slices.DeleteFunc(words(s), func(w string) bool { return slices.Contains(stopWords, w) })
}

// Word is a word of a text with its weight in the sentiment.
type Word struct {
	Text   string
	Weight float64
}

// Sentiment returns a score from -1 (negative) to 1 (positive), 0 without
// finance words, and the words behind it.
func Sentiment(s string) (score float64, list []Word) {
	w := words(s)
	t := 0.0
	for i, x := range w {
		k, ok := lexicon[stem(x)]
		if !ok {
			continue
		}
		before := w[max(i-3, 0):i]
		if slices.ContainsFunc(before, func(b string) bool { return slices.Contains(negations, b) }) {
			k *= -0.75
		}
		if i > 0 && slices.Contains(stronger, w[i-1]) {
			k *= 1.5
		} else if i > 0 && slices.Contains(weaker, w[i-1]) {
			k *= 0.5
		}
		t += k
		list = append(list, Word{x, k})
	}
	return t / math.Sqrt(t*t+4), list
}

// Label is positive, neutral or negative.
func Label(score float64) string {
	switch {
	case score > 0.2:
		return "positive"
	case score < -0.2:
		return "negative"
	}
	return "neutral"
}

func hasLetter(s string) bool { return strings.ContainsFunc(s, unicode.IsLetter) }

func sentences(s string) float64 {
	n := 0
	for _, x := range strings.FieldsFunc(s, func(c rune) bool { return c == '.' || c == '!' || c == '?' }) {
		if hasLetter(x) {
			n++
		}
	}
	return float64(max(n, 1))
}

func syllables(w string) int {
	n, vowel := 0, false
	for _, c := range w {
		v := strings.ContainsRune("aeiouy", c)
		if v && !vowel {
			n++
		}
		vowel = v
	}
	if n > 1 && strings.HasSuffix(w, "e") && !strings.HasSuffix(w, "le") {
		n--
	}
	return max(n, 1)
}

// readable runs g with the words per sentence and syllables per word.
func readable(g func(length, syllables float64) float64) func(a args) any {
	return func(a args) any {
		w := slices.DeleteFunc(words(a.text(0)), func(w string) bool { return !hasLetter(w) })
		if len(w) == 0 {
			return nil
		}
		n := 0
		for _, x := range w {
			n += syllables(x)
		}
		return g(float64(len(w))/sentences(a.text(0)), float64(n)/float64(len(w)))
	}
}

func count(w []string) map[string]float64 {
	m := map[string]float64{}
	for _, x := range w {
		m[x]++
	}
	return m
}

// edits is the Levenshtein distance.
func edits(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		corner := row[0]
		row[0] = i + 1
		for j := range b {
			d := corner
			if a[i] != b[j] {
				d = min(corner, row[j], row[j+1]) + 1
			}
			corner, row[j+1] = row[j+1], d
		}
	}
	return row[len(b)]
}

func jaro(a, b []rune) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	reach := max(max(len(a), len(b))/2-1, 0)
	used := make([]bool, len(b))
	var x []rune
	for i, c := range a {
		for j := max(i-reach, 0); j < min(i+reach+1, len(b)); j++ {
			if !used[j] && b[j] == c {
				used[j] = true
				x = append(x, c)
				break
			}
		}
	}
	if len(x) == 0 {
		return 0
	}
	moved, k := 0, 0
	for j, u := range used {
		if u {
			if b[j] != x[k] {
				moved++
			}
			k++
		}
	}
	m := float64(len(x))
	return (m/float64(len(a)) + m/float64(len(b)) + (m-float64(moved/2))/m) / 3
}

func init() {
	for list, weight := range map[string]float64{positiveWords: 1, strongPositive: 2, negativeWords: -1, strongNegative: -2} {
		for _, w := range strings.Fields(list) {
			lexicon[stem(w)] = weight
		}
	}
	add("text",
		f("tokens(text text)", "Words in lower case", func(a args) any { return words(a.text(0)) }),
		f("keywords(text text)", "Words without stop words like \"the\"", func(a args) any { return keywords(a.text(0)) }),
		f("stems(text text)", "Word stems without stop words, rising and rises are rise", func(a args) any {
			w := keywords(a.text(0))
			for i := range w {
				w[i] = stem(w[i])
			}
			return w
		}),
		f("ngrams(text text, n=2)", "Groups of n words that follow each other", func(a args) any {
			if !between(a.num(1), 1, 10) {
				return nil
			}
			w, n, out := words(a.text(0)), int(a.num(1)), []string{}
			for i := n; i <= len(w); i++ {
				out = append(out, strings.Join(w[i-n:i], " "))
			}
			return out
		}),
		f("word_count(text text)", "Number of words", func(a args) any { return float64(len(words(a.text(0)))) }),
		f("sentence_count(text text)", "Number of sentences", func(a args) any { return sentences(a.text(0)) }),
		f("lexical_diversity(text text)", "Different words / all words", func(a args) any {
			w := words(a.text(0))
			return float64(len(count(w))) / float64(len(w))
		}),
		f("flesch_reading_ease(text text)", "Readability of English, 90 is easy and 30 difficult", readable(func(l, s float64) float64 { return 206.835 - 1.015*l - 84.6*s })),
		f("flesch_kincaid_grade(text text)", "US school grade needed to read an English text", readable(func(l, s float64) float64 { return 0.39*l + 11.8*s - 15.59 })),
		f("sentiment_score(text text)", "Finance sentiment, -1 to 1, from a list of English words with negation", func(a args) any {
			s, _ := Sentiment(a.text(0))
			return s
		}),
		f("sentiment_label(text text)", "positive, neutral or negative", func(a args) any {
			s, _ := Sentiment(a.text(0))
			return Label(s)
		}),
		f("sentiment_words(text text)", "The words behind sentiment_score, with + or -", func(a args) any {
			_, list := Sentiment(a.text(0))
			out := []string{}
			for _, w := range list {
				if w.Weight > 0 {
					out = append(out, "+"+w.Text)
				} else {
					out = append(out, "-"+w.Text)
				}
			}
			return out
		}),
		f("jaccard_similarity(a text, b text)", "Shared words / all words, 0 to 1", func(a args) any {
			x, y, both := count(words(a.text(0))), count(words(a.text(1))), 0.0
			for w := range x {
				both += flag(y[w] > 0)
			}
			return both / (float64(len(x)+len(y)) - both)
		}),
		f("text_cosine(a text, b text)", "Cosine similarity of the word counts, 0 to 1", func(a args) any {
			x, y := count(words(a.text(0))), count(words(a.text(1)))
			s, p, q := 0.0, 0.0, 0.0
			for w, n := range x {
				s += n * y[w]
				p += n * n
			}
			for _, n := range y {
				q += n * n
			}
			return s / math.Sqrt(p*q)
		}),
		f("edit_similarity(a text, b text)", "1 - edits needed / length", func(a args) any {
			x, y := []rune(a.text(0)), []rune(a.text(1))
			return 1 - float64(edits(x, y))/float64(max(len(x), len(y), 1))
		}),
		f("jaro_winkler(a text, b text)", "Similarity of names, 0 to 1", func(a args) any {
			x, y := []rune(a.text(0)), []rune(a.text(1))
			s, n := jaro(x, y), 0
			for n < min(len(x), len(y), 4) && x[n] == y[n] {
				n++
			}
			if s > 0.7 {
				s += 0.1 * float64(n) * (1 - s)
			}
			return s
		}),
	)
}
