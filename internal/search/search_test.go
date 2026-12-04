package search

import (
	"reflect"
	"slices"
	"testing"

	"github.com/lmoroz/local-video-viewer-ai-generated/internal/library"
)

func titles(vs []library.Video) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Title)
	}
	return out
}

func vids(ts ...string) []library.Video {
	out := make([]library.Video, len(ts))
	for i, t := range ts {
		out[i] = library.Video{Title: t, Filename: t + ".mp4"}
	}
	return out
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"  Ёжик Йода Café  ": "ежик иода cafe",
		"JavaScript":         "javascript",
		"naïve résumé":       "naive resume",
	}
	for in, want := range tests {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseQuery(t *testing.T) {
	got := parseQuery(`+"Exact Phrase" +Must word "loose phrase"` + " nbsp")
	want := []token{
		{value: "exact phrase", phrase: true, required: true},
		{value: "must", stem: stem("must"), required: true},
		{value: "word", stem: stem("word")},
		{value: "loose phrase", phrase: true},
		{value: "nbsp", stem: stem("nbsp")}, // JS \s splits on U+00A0 too
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseQuery() =\n %+v\nwant\n %+v", got, want)
	}
}

func TestScoring(t *testing.T) {
	tests := []struct {
		name  string
		title string
		query string
		want  int
	}{
		{"exact word", "Собеседование по JavaScript", "javascript", scoreWord},
		{"stem", "Собеседование по JavaScript", "собеседования", scoreStem},
		{"substring", "Собеседование по JavaScript", "собес", scoreSubstring},
		{"phrase", "JavaScript - The Hard Parts", `"the hard parts"`, scorePhrase},
		{"phrase across punctuation fails", "JavaScript - The Hard Parts", `"javascript the"`, 0},
		{"diacritics and case", "Café Tour", "CAFE", scoreWord},
		{"й matches и", "Мой курс", "мои", scoreWord},
		{"scores add up", "Closures in JavaScript", "closures javascript", 2 * scoreWord},
		{"optional miss adds nothing", "Closures in JavaScript", "closures python", scoreWord},
		{"required miss excludes", "Closures in JavaScript", "closures +python", 0},
		{"required phrase hit", "Closures in JavaScript", `+"in javascript"`, scorePhrase},
		{"no match", "Closures", "promises", 0},
		{"punctuation in a query word only matches as a substring", "Closures, explained", "closures,", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := score(library.Video{Title: tt.title}, parseQuery(tt.query)); got != tt.want {
				t.Errorf("score(%q, %q) = %d, want %d", tt.title, tt.query, got, tt.want)
			}
		})
	}
}

func TestVideosRanking(t *testing.T) {
	videos := []library.Video{
		{Title: "Promise basics", Filename: "a.mp4"},                             // exact word -> 50
		{Title: "Promises deep dive", Filename: "b.mp4", UploadDate: "20240101"}, // stem -> 30
		{Title: "Promises in practice", Filename: "c.mp4", UploadDate: "20250101"},
		{Title: "Unrelated", Filename: "d.mp4"},
		{Title: "promisekit tour", Filename: "e.mp4"}, // substring -> 10
	}
	got := titles(Videos(videos, "promise"))
	want := []string{"Promise basics", "Promises in practice", "Promises deep dive", "promisekit tour"}
	if !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestVideosTieBreakByTitleCollation(t *testing.T) {
	// Without upload dates equal scores fall back to en-US collation, which
	// ignores case: "apple" < "Banana" (a byte compare would put "Banana" first).
	got := titles(Videos(vids("Banana js", "apple js", "Cherry js"), "js"))
	if want := []string{"apple js", "Banana js", "Cherry js"}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestVideosEmpty(t *testing.T) {
	for _, q := range []string{"", "   ", `""`} {
		got := Videos(vids("anything"), q)
		if got == nil || len(got) != 0 {
			t.Errorf("Videos(%q) = %#v, want an empty non-nil slice", q, got)
		}
	}
	if got := Videos(nil, "x"); got == nil {
		t.Error("Videos(nil) returned nil, want an empty slice")
	}
}

func TestVideosFallsBackToFilename(t *testing.T) {
	got := Videos([]library.Video{{Filename: "lecture 01.mp4"}}, "lecture")
	if len(got) != 1 {
		t.Fatalf("got %d results, want 1", len(got))
	}
}
