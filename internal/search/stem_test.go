package search

import "testing"

// Expected values are what natural's PorterStemmerRu / PorterStemmer return
// (the Node backend). The full port was checked against natural on ~51k words.
func TestStem(t *testing.T) {
	tests := []struct{ word, want string }{
		{"собеседование", "собеседован"},
		{"собеседования", "собеседован"},
		{"собеседованиям", "собеседован"},
		{"активности", "активност"},
		{"активность", "активн"},
		{"абсолютизируются", "абсолютизируют"},
		{"агрегированнои", "агрегировано"},
		{"адресуются", "адресуют"},
		{"сделавшись", "сдел"},
		{"прочитавши", "прочит"},
		{"красивейший", "красив"},
		{"программирования", "программирован"},
		{"функции", "функц"},
		{"замыкания", "замыкан"},
		{"петель", "петел"},
		{"провязать", "провяза"},
		{"вязание", "вязан"},
		{"ии", "и"},
		{"я", "я"},
		{"сон", "сон"},
		{"closure", "closur"},
		{"closures", "closur"},
		{"promises", "promis"},
		{"asynchronous", "asynchron"},
		{"prototypes", "prototyp"},
		{"classes", "class"},
		{"questions", "question"},
		{"running", "run"},
		{"generators", "gener"},
		{"javascript", "javascript"},
	}
	for _, tt := range tests {
		if got := stem(tt.word); got != tt.want {
			t.Errorf("stem(%q) = %q, want %q", tt.word, got, tt.want)
		}
	}
}
