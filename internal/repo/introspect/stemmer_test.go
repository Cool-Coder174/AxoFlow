package introspect

import (
	"testing"
)

func TestSimpleStemmer(t *testing.T) {
	s := &SimpleStemmer{}
	tests := []struct {
		input, want string
	}{
		{"running", "runn"},
		{"tests", "test"},
		{"services", "servic"},
		{"handler", "handl"},
		{"modules", "modul"},
		{"fix", "fix"},   // too short to stem
		{"api", "api"},   // too short
		{"able", "able"}, // too short for suffix rules
	}
	for _, tt := range tests {
		got := s.Stem(tt.input)
		if got != tt.want {
			t.Errorf("SimpleStemmer.Stem(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestPorterStemmer(t *testing.T) {
	s := &PorterStemmer{}
	tests := []struct {
		input, want string
	}{
		{"caresses", "caress"},
		{"ponies", "poni"},
		{"cats", "cat"},
		{"feed", "feed"},
		{"agreed", "agre"},
		{"plastered", "plaster"},
		{"bled", "bled"},
		{"motoring", "motor"},
		{"sing", "sing"},
		{"happy", "happi"},
		{"sky", "sky"},
		{"relational", "relat"},
		{"conditional", "condit"},
		{"triplicate", "triplic"},
		{"formalize", "formal"},
		{"electriciti", "electr"},
		{"hopeful", "hope"},
		{"goodness", "good"},
	}
	for _, tt := range tests {
		got := s.Stem(tt.input)
		if got != tt.want {
			t.Errorf("PorterStemmer.Stem(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestStemmerInterface(t *testing.T) {
	// Verify both stemmers implement the interface
	var _ Stemmer = &SimpleStemmer{}
	var _ Stemmer = &PorterStemmer{}
}

func TestActiveStemmerDefault(t *testing.T) {
	if ActiveStemmer == nil {
		t.Fatal("ActiveStemmer should have a default value")
	}
	result := ActiveStemmer.Stem("running")
	if result == "" {
		t.Fatal("stemming should produce non-empty result")
	}
}
