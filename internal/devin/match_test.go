package devin

import "testing"

func TestMatchBracketTreatsTemplateSubstitutionsAsCode(t *testing.T) {
	for _, c := range []struct {
		src  string
		want int
	}{
		{"{a:`}`}", 6},
		{"{a:`${ {b:1} }`}", 15},
		{"{a:`${`}`}`}", 11},
		{`{a:"}",b:'}'}`, 12},
		{"{a:`it's`}", 9},
	} {
		got, err := matchBracket(c.src, 0, '{', '}')
		if err != nil || got != c.want {
			t.Errorf("matchBracket(%q) = %d, %v; want %d", c.src, got, err, c.want)
		}
	}
	if _, err := matchBracket("{a:`${ {b:1 `}", 0, '{', '}'); err == nil {
		t.Error("an unclosed substitution must not match")
	}
}
