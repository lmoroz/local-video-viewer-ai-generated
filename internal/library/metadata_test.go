package library

import (
	"reflect"
	"testing"
)

func TestParseMetadata(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Metadata
	}{
		{
			name: "known fields are kept",
			in: `{"id":"vid1","title":"Test Video","fulltitle":"Full","uploader":"U","upload_date":"20240102",
				"timestamp":1704153600,"duration":120.5,"uploader_url":"https://u","channel_url":"https://c",
				"chapters":[{"start_time":0,"end_time":60.5,"title":"Intro"}]}`,
			want: Metadata{
				ID: "vid1", Title: "Test Video", FullTitle: "Full", Uploader: "U", UploadDate: "20240102",
				Timestamp: 1704153600, Duration: 120.5, UploaderURL: "https://u", ChannelURL: "https://c",
				Chapters: []Chapter{{StartTime: 0, EndTime: 60.5, Title: "Intro"}},
			},
		},
		{
			name: "unknown fields are dropped",
			in:   `{"id":"123","dangerousField":"DROP TABLE","title":"Valid","formats":[{"url":"x"}]}`,
			want: Metadata{ID: "123", Title: "Valid"},
		},
		{
			// The Node backend (Zod) discarded the whole object here.
			name: "null fields stay empty, the rest is kept",
			in:   `{"id":"a","title":"T","chapters":null,"duration":null,"upload_date":null}`,
			want: Metadata{ID: "a", Title: "T"},
		},
		{
			// The Node backend (Zod) discarded the whole object here.
			name: "a field of the wrong type is skipped, the rest is kept",
			in:   `{"id":"a","duration":"long","title":"T"}`,
			want: Metadata{ID: "a", Title: "T"},
		},
		{name: "malformed JSON", in: `{"id":"a",`, want: Metadata{}},
		{name: "not an object", in: `[1,2,3]`, want: Metadata{}},
		{name: "empty input", in: ``, want: Metadata{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseMetadata([]byte(tt.in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseMetadata() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
