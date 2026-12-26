package ner

import (
	"slices"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Apple CEO Tim Cook said on Monday that sales in China rose 12.5% to $89.5 billion.",
			[]string{"Apple/ORGANIZATION", "Tim Cook/PERSON", "Monday/DATE", "China/LOCATION", "12.5%/PERCENT", "$89.5 billion/MONEY"}},
		{"Shares of Acme Widgets Inc. (NYSE: ACW) fell on March 3, 2025. Acme had warned investors.",
			[]string{"Acme Widgets Inc./ORGANIZATION", "NYSE/ORGANIZATION", "ACW/TICKER", "March 3, 2025/DATE"}},
		{"Zorblax Corp. bought Foo, Inc. for €20 million. Zorblax paid in cash.",
			[]string{"Zorblax Corp./ORGANIZATION", "Foo, Inc./ORGANIZATION", "€20 million/MONEY", "Zorblax/ORGANIZATION"}},
		{"Mr. Okonkwo met Senator Zed Quux in Washington.",
			[]string{"Okonkwo/PERSON", "Zed Quux/PERSON", "Washington/LOCATION"}},
		{"Zed Quux, chief economist at Bank of America, expects a cut. Quux was early.",
			[]string{"Zed Quux/PERSON", "Bank of America/ORGANIZATION", "Quux/PERSON"}},
		{"The Department of Justice and the SEC sued Boston Widgets Inc in New York.",
			[]string{"Department of Justice/ORGANIZATION", "SEC/ORGANIZATION", "Boston Widgets Inc/ORGANIZATION", "New York/LOCATION"}},
		{"The New York Stock Exchange opened late.", []string{"New York Stock Exchange/ORGANIZATION"}},
		{"Henry Ford built cars, and Ford still does.", []string{"Henry Ford/PERSON", "Ford/ORGANIZATION"}},
		{"I bought $TSLA and $BRK.B yesterday for 300 dollars.",
			[]string{"TSLA/TICKER", "BRK.B/TICKER", "yesterday/DATE", "300 dollars/MONEY"}},
		{"McDonald's and Tesla's profits, and Johnson & Johnson too.",
			[]string{"McDonald's/ORGANIZATION", "Tesla/ORGANIZATION", "Johnson & Johnson/ORGANIZATION"}},
		{"Target prices rose. Retailers such as Target gained.", []string{"Target/ORGANIZATION"}},
		{"Results for Q3 2024 are due on 2024-10-31.", []string{"Q3 2024/DATE", "2024-10-31/DATE"}},
		{"The U.S. economy may grow. It may not.", []string{"U.S./LOCATION"}},
		{"nothing to see here", nil},
		{"", nil},
	} {
		var got []string
		for _, e := range Find(c.text) {
			got = append(got, e.Text+"/"+e.Label)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q\n got %q\nwant %q", c.text, got, c.want)
		}
	}
}

func TestOffsetsCountCharacters(t *testing.T) {
	text := "Café owner José García met Tim Cook in Zürich, then in Paris for €5 million."
	r := []rune(text)
	es := Find(text)
	if len(es) < 3 {
		t.Fatalf("found %v", es)
	}
	last := 0
	for _, e := range es {
		if e.Start < last || string(r[e.Start:e.End]) != e.Text {
			t.Errorf("%+v doesn't match the text", e)
		}
		last = e.End
		if !slices.Contains(Labels, e.Label) {
			t.Errorf("label %s isn't listed", e.Label)
		}
	}
}

func FuzzFind(f *testing.F) {
	for _, s := range []string{"Mr.", "Bank of", "Foo, Inc", "$A.", "\xff Tim Cook \xfe", "President", "A & B & C, the CEO"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, e := range Find(s) {
			if e.End <= e.Start || !strings.Contains(s, e.Text) {
				t.Errorf("%q gives %+v", s, e)
			}
		}
	})
}
