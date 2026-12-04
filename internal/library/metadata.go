// Package library indexes a yt-dlp shaped video library on disk.
package library

import (
	"encoding/json"
	"errors"
)

// Chapter is a chapter marker from a yt-dlp *.info.json file.
type Chapter struct {
	StartTime float64 `json:"start_time"`
	EndTime   float64 `json:"end_time"`
	Title     string  `json:"title"`
}

// Metadata is the subset of a yt-dlp *.info.json file the UI needs.
// Every field is optional; absent fields are omitted from JSON.
type Metadata struct {
	ID          string    `json:"id,omitempty"`
	Title       string    `json:"title,omitempty"`
	FullTitle   string    `json:"fulltitle,omitempty"`
	Uploader    string    `json:"uploader,omitempty"`
	UploadDate  string    `json:"upload_date,omitempty"`
	Timestamp   float64   `json:"timestamp,omitempty"`
	Duration    float64   `json:"duration,omitempty"`
	UploaderURL string    `json:"uploader_url,omitempty"`
	ChannelURL  string    `json:"channel_url,omitempty"`
	Chapters    []Chapter `json:"chapters,omitempty"`
}

// ParseMetadata extracts Metadata from the raw contents of a *.info.json file.
//
// Unknown fields are dropped. A JSON null leaves the field empty, and a field of
// the wrong type is skipped without losing the others. Malformed JSON yields an
// empty Metadata.
func ParseMetadata(data []byte) Metadata {
	var m Metadata
	if err := json.Unmarshal(data, &m); err != nil {
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			return Metadata{}
		}
		// encoding/json keeps decoding after a type mismatch, so m holds every
		// field that did match.
	}
	return m
}
