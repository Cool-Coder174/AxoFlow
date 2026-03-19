package introspect

import "strings"

// Stemmer reduces words to their root forms for indexing and search.
type Stemmer interface {
	Stem(word string) string
}

// DefaultStemmer returns the currently configured stemmer.
// Falls back to SimpleStemmer if nothing else is configured.
var ActiveStemmer Stemmer = &SimpleStemmer{}

// SimpleStemmer applies lightweight suffix stripping. Fast and CGO-free.
// Good enough for domain keyword extraction; imprecise for linguistic analysis.
type SimpleStemmer struct{}

func (s *SimpleStemmer) Stem(word string) string {
	if len(word) <= 4 {
		return word
	}
	suffixes := []struct {
		suffix string
		minLen int
	}{
		{"ies", 5}, {"ing", 5}, {"tion", 6}, {"ment", 6},
		{"ness", 6}, {"able", 6}, {"ible", 6}, {"ous", 5},
		{"ers", 5}, {"es", 5}, {"ed", 5}, {"ly", 5},
		{"er", 5}, {"s", 5},
	}
	for _, sf := range suffixes {
		if len(word) >= sf.minLen && strings.HasSuffix(word, sf.suffix) {
			stem := strings.TrimSuffix(word, sf.suffix)
			if sf.suffix == "ies" && len(stem) > 0 {
				stem += "y"
			}
			if len(stem) >= 3 {
				return stem
			}
		}
	}
	return word
}

// PorterStemmer implements the Porter stemming algorithm in pure Go.
// More accurate than SimpleStemmer for English text.
type PorterStemmer struct{}

func (p *PorterStemmer) Stem(word string) string {
	if len(word) <= 2 {
		return word
	}
	w := strings.ToLower(word)
	w = porterStep1a(w)
	w = porterStep1b(w)
	w = porterStep1c(w)
	w = porterStep2(w)
	w = porterStep3(w)
	w = porterStep4(w)
	w = porterStep5(w)
	return w
}

func porterMeasure(stem string) int {
	// Count VC sequences (consonant-vowel transitions)
	m := 0
	isVowel := false
	for _, r := range stem {
		v := isPorterVowel(byte(r), stem)
		if v && !isVowel {
			isVowel = true
		} else if !v && isVowel {
			m++
			isVowel = false
		}
	}
	return m
}

func isPorterVowel(c byte, _ string) bool {
	return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u'
}

func containsVowel(s string) bool {
	for _, c := range s {
		if isPorterVowel(byte(c), s) {
			return true
		}
	}
	return false
}

func endsDoubleConsonant(s string) bool {
	if len(s) < 2 {
		return false
	}
	return s[len(s)-1] == s[len(s)-2] && !isPorterVowel(s[len(s)-1], s)
}

func endsCVC(s string) bool {
	if len(s) < 3 {
		return false
	}
	c1, v, c2 := s[len(s)-3], s[len(s)-2], s[len(s)-1]
	return !isPorterVowel(c1, s) && isPorterVowel(v, s) && !isPorterVowel(c2, s) &&
		c2 != 'w' && c2 != 'x' && c2 != 'y'
}

func porterReplace(w, suffix, replacement string, minMeasure int) (string, bool) {
	if strings.HasSuffix(w, suffix) {
		stem := w[:len(w)-len(suffix)]
		if porterMeasure(stem) > minMeasure {
			return stem + replacement, true
		}
		return w, true // matched suffix but measure too low
	}
	return w, false
}

func porterStep1a(w string) string {
	if strings.HasSuffix(w, "sses") {
		return w[:len(w)-2]
	}
	if strings.HasSuffix(w, "ies") {
		return w[:len(w)-2]
	}
	if strings.HasSuffix(w, "ss") {
		return w
	}
	if strings.HasSuffix(w, "s") {
		return w[:len(w)-1]
	}
	return w
}

func porterStep1b(w string) string {
	if strings.HasSuffix(w, "eed") {
		stem := w[:len(w)-3]
		if porterMeasure(stem) > 0 {
			return w[:len(w)-1] // eed -> ee
		}
		return w
	}

	modified := false
	if strings.HasSuffix(w, "ed") {
		stem := w[:len(w)-2]
		if containsVowel(stem) {
			w = stem
			modified = true
		}
	} else if strings.HasSuffix(w, "ing") {
		stem := w[:len(w)-3]
		if containsVowel(stem) {
			w = stem
			modified = true
		}
	}

	if modified {
		if strings.HasSuffix(w, "at") || strings.HasSuffix(w, "bl") || strings.HasSuffix(w, "iz") {
			return w + "e"
		}
		if endsDoubleConsonant(w) && !strings.HasSuffix(w, "l") && !strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "z") {
			return w[:len(w)-1]
		}
		if porterMeasure(w) == 1 && endsCVC(w) {
			return w + "e"
		}
	}
	return w
}

func porterStep1c(w string) string {
	if strings.HasSuffix(w, "y") {
		stem := w[:len(w)-1]
		if containsVowel(stem) {
			return stem + "i"
		}
	}
	return w
}

func porterStep2(w string) string {
	replacements := []struct{ suffix, replacement string }{
		{"ational", "ate"}, {"tional", "tion"}, {"enci", "ence"}, {"anci", "ance"},
		{"izer", "ize"}, {"abli", "able"}, {"alli", "al"}, {"entli", "ent"},
		{"eli", "e"}, {"ousli", "ous"}, {"ization", "ize"}, {"ation", "ate"},
		{"ator", "ate"}, {"alism", "al"}, {"iveness", "ive"}, {"fulness", "ful"},
		{"ousness", "ous"}, {"aliti", "al"}, {"iviti", "ive"}, {"biliti", "ble"},
	}
	for _, r := range replacements {
		if result, matched := porterReplace(w, r.suffix, r.replacement, 0); matched {
			return result
		}
	}
	return w
}

func porterStep3(w string) string {
	replacements := []struct{ suffix, replacement string }{
		{"icate", "ic"}, {"ative", ""}, {"alize", "al"},
		{"iciti", "ic"}, {"ical", "ic"}, {"ful", ""}, {"ness", ""},
	}
	for _, r := range replacements {
		if result, matched := porterReplace(w, r.suffix, r.replacement, 0); matched {
			return result
		}
	}
	return w
}

func porterStep4(w string) string {
	suffixes := []string{
		"al", "ance", "ence", "er", "ic", "able", "ible", "ant",
		"ement", "ment", "ent", "ion", "ou", "ism", "ate", "iti",
		"ous", "ive", "ize",
	}
	for _, s := range suffixes {
		if strings.HasSuffix(w, s) {
			stem := w[:len(w)-len(s)]
			if porterMeasure(stem) > 1 {
				if s == "ion" {
					if len(stem) > 0 && (stem[len(stem)-1] == 's' || stem[len(stem)-1] == 't') {
						return stem
					}
					continue
				}
				return stem
			}
		}
	}
	return w
}

func porterStep5(w string) string {
	if strings.HasSuffix(w, "e") {
		stem := w[:len(w)-1]
		m := porterMeasure(stem)
		if m > 1 || (m == 1 && !endsCVC(stem)) {
			return stem
		}
	}
	if strings.HasSuffix(w, "ll") && porterMeasure(w[:len(w)-1]) > 1 {
		return w[:len(w)-1]
	}
	return w
}
