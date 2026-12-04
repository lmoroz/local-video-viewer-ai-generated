// Package search ranks library videos by how well their titles match a query.
package search

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/lmoroz/local-video-viewer-ai-generated/internal/library"
)

// Scores per matched query token.
const (
	scorePhrase    = 100 // "exact phrase" found in the title
	scoreWord      = 50  // a title word equals the query word
	scoreStem      = 30  // a title word has the same stem
	scoreSubstring = 10  // a title word contains the query word
)

// jsSpace is JavaScript's \s, which also covers Unicode spaces (Go's \s is ASCII only).
const jsSpace = `\t\n\x0B\f\r \x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}`

var (
	queryToken    = regexp.MustCompile(`([+])?"([^"]+)"|([+])?([^` + jsSpace + `"]+)`)
	wordSeparator = regexp.MustCompile(`[^a-zа-яё0-9]+`)
	stripMarks    = runes.Remove(runes.In(unicode.Diacritic))
)

type token struct {
	value    string
	stem     string // words only
	phrase   bool
	required bool // prefixed with +
}

// Videos returns the videos whose titles match query, best match first. The
// query supports "exact phrases", +required terms and plain words; a video
// that misses a required term is dropped.
func Videos(videos []library.Video, query string) []library.Video {
	tokens := parseQuery(query)
	type scored struct {
		video library.Video
		score int
	}
	var hits []scored
	for _, v := range videos {
		if s := score(v, tokens); s > 0 {
			hits = append(hits, scored{v, s})
		}
	}

	col := collate.New(language.AmericanEnglish) // the Node backend's default locale; not safe for concurrent use
	slices.SortStableFunc(hits, func(a, b scored) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if a.video.UploadDate != "" && b.video.UploadDate != "" {
			return strings.Compare(b.video.UploadDate, a.video.UploadDate)
		}
		return col.CompareString(title(a.video), title(b.video))
	})

	out := make([]library.Video, len(hits)) // never nil: the API returns [] for no hits
	for i, h := range hits {
		out[i] = h.video
	}
	return out
}

func title(v library.Video) string {
	if v.Title != "" {
		return v.Title
	}
	return v.Filename
}

func score(v library.Video, tokens []token) int {
	normTitle := normalize(title(v))
	words := splitWords(normTitle)
	stems := make([]string, len(words))
	for i, w := range words {
		stems[i] = stem(w)
	}
	total := 0
	for _, t := range tokens {
		s := 0
		switch {
		case t.phrase:
			if strings.Contains(normTitle, t.value) {
				s = scorePhrase
			}
		case slices.Contains(words, t.value):
			s = scoreWord
		case t.stem != "" && slices.Contains(stems, t.stem):
			s = scoreStem
		case slices.ContainsFunc(words, func(w string) bool { return strings.Contains(w, t.value) }):
			s = scoreSubstring
		}
		if t.required && s == 0 {
			return 0
		}
		total += s
	}
	return total
}

func parseQuery(query string) []token {
	var tokens []token
	for _, m := range queryToken.FindAllStringSubmatch(normalize(query), -1) {
		switch {
		case m[2] != "":
			tokens = append(tokens, token{value: m[2], phrase: true, required: m[1] != ""})
		case m[4] != "":
			tokens = append(tokens, token{value: m[4], stem: stem(m[4]), required: m[3] != ""})
		}
	}
	return tokens
}

// normalize lower-cases text and strips diacritics (NFD without marks), like
// the Node backend; e.g. "й" becomes "и" and "ё" becomes "е".
func normalize(text string) string {
	s, _, err := transform.String(transform.Chain(norm.NFD, stripMarks), text)
	if err != nil {
		s = text
	}
	return strings.TrimSpace(strings.ToLower(s))
}

func splitWords(normalized string) []string {
	var words []string
	for _, w := range wordSeparator.Split(normalized, -1) {
		if w != "" {
			words = append(words, w)
		}
	}
	return words
}
