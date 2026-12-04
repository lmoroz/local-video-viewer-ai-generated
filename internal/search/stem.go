package search

import (
	"regexp"
	"strings"

	porter "github.com/reiver/go-porterstemmer"
)

var cyrillic = regexp.MustCompile(`[а-яё]`)

// stem reduces a lower-cased word to its stem: Russian rules for words with
// Cyrillic letters, the classic Porter algorithm otherwise.
func stem(word string) string {
	if cyrillic.MatchString(word) {
		return stemRu(word)
	}
	return porter.StemString(word)
}

// The Russian stemmer is a line-by-line port of PorterStemmerRu from the npm
// package "natural" (MIT, (c) 2012 Polyakov Vladimir, Chris Umbel), which the
// Node backend used. It is a simplified Porter variant, not Snowball; keeping
// it means titles and queries stem exactly as before, so ranking is unchanged.

type rule struct {
	re   *regexp.Regexp
	repl string
}

func rules(pairs ...string) []rule {
	out := make([]rule, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, rule{regexp.MustCompile(pairs[i]), pairs[i+1]})
	}
	return out
}

var (
	ruVowels          = regexp.MustCompile(`^(.*?[аеиоюяуыиэ])(.*)$`)
	ruPerfectiveGer   = rules(`[ая]в(ши|шись)$`, ``, `(ив|ивши|ившись|ывши|ывшись|ыв)$`, ``)
	ruAdjective       = rules(`(ее|ие|ые|ое|ими|ыми|ей|ий|ый|ой|ем|им|ым|ом|его|ого|ему|ому|их|ых|ую|юю|ая|яя|ою|ею)$`, ``)
	ruParticiple      = rules(`([ая])(ем|нн|вш|ющ|щ)$`, `${1}`, `(ивш|ывш|ующ)$`, ``)
	ruReflexive       = rules(`(ся|сь)$`, ``)
	ruVerb            = rules(`([ая])(ла|на|ете|йте|ли|й|л|ем|н|ло|но|ет|ют|ны|ть|ешь|нно)$`, `${1}`, `(ила|ыла|ена|ейте|уйте|ите|или|ыли|ей|уй|ил|ыл|им|ым|ен|ило|ыло|ено|ят|ует|ит|ыт|ены|ить|ыть|ишь|ую|ю)$`, ``)
	ruNoun            = rules(`(а|ев|ов|ие|ье|е|иями|ями|ами|еи|ии|и|ией|ей|ой|ий|й|иям|ям|ием|ем|ам|ом|о|у|ах|иях|ях|ы|ь|ию|ью|ю|ия|ья|я)$`, ``)
	ruSuperlative     = rules(`(ейш|ейше)$`, ``)
	ruDerivational    = rules(`(ост|ость)$`, ``)
	ruTrailingI       = regexp.MustCompile(`и$`)
	ruDoubleN         = regexp.MustCompile(`(н)н`)
	ruTrailingSoftSgn = regexp.MustCompile(`ь$`)
)

// apply mirrors natural's attemptReplacePatterns: the first matching rule
// wins; ok is false (JS null) when none matches.
func apply(token string, rs []rule) (string, bool) {
	for _, r := range rs {
		if r.re.MatchString(token) {
			return r.re.ReplaceAllString(token, r.repl), true
		}
	}
	return "", false
}

// or mirrors JS `a || b` for a nullable string: b when a is null or "".
func or(a string, ok bool, b string) string {
	if ok && a != "" {
		return a
	}
	return b
}

func adjectival(token string) (string, bool) {
	result, ok := apply(token, ruAdjective)
	if !ok {
		return "", false
	}
	p, pok := apply(result, ruParticiple)
	return or(p, pok, result), true
}

func stemRu(token string) string {
	token = strings.ReplaceAll(strings.ToLower(token), "ё", "е")
	m := ruVowels.FindStringSubmatch(token)
	if m == nil {
		return token
	}
	head, rv := m[1], m[2]
	r2 := ruVowels.FindStringSubmatch(rv)

	result, ok := apply(rv, ruPerfectiveGer)
	if !ok {
		refl, rok := apply(rv, ruReflexive)
		reflexive := or(refl, rok, rv)
		if result, ok = adjectival(reflexive); !ok {
			if result, ok = apply(reflexive, ruVerb); !ok {
				if result, ok = apply(reflexive, ruNoun); !ok {
					result = reflexive
				}
			}
		}
	}
	result = ruTrailingI.ReplaceAllString(result, "")

	derivational := result
	if r2 != nil && r2[2] != "" {
		if _, ok := apply(r2[2], ruDerivational); ok {
			// natural would call .replace on null here and throw if result
			// itself has no derivational suffix; keep result instead.
			if d, ok := apply(result, ruDerivational); ok {
				derivational = d
			}
		}
	}
	s, sok := apply(derivational, ruSuperlative)
	superlative := or(s, sok, derivational)
	superlative = ruDoubleN.ReplaceAllString(superlative, "${1}")
	superlative = ruTrailingSoftSgn.ReplaceAllString(superlative, "")
	return head + superlative
}
