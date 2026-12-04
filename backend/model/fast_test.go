package model

import (
	"strings"
	"testing"
	"time"
)

// ParseTimestamp matches time.Parse(time.RFC3339Nano) across UTC fast-path, offset, leap-year, and invalid inputs.
func TestParseTimestampMatchesStdlib(t *testing.T) {
	cases := []string{
		"2026-04-19T12:34:56Z",
		"2026-04-19T12:34:56.1Z",
		"2026-04-19T12:34:56.123Z",
		"2026-04-19T12:34:56.123456Z",
		"2026-04-19T12:34:56.123456789Z",
		"2024-02-29T23:59:59.999999999Z",
		"2000-02-29T00:00:00Z",
		"0000-01-01T00:00:00Z",
		"2026-04-19T12:34:56+08:00",
		"2026-04-19T12:34:56.5-05:30",
		// Invalid cases that must match stdlib rejection
		"",
		"not-a-timestamp",
		"2025-02-29T00:00:00Z",
		"1900-02-29T00:00:00Z",
		"2026-04-31T00:00:00Z",
		"2026-00-10T00:00:00Z",
		"2026-13-10T00:00:00Z",
		"2026-04-10T24:00:00Z",
		"2026-04-10T12:60:00Z",
		"2026-04-10T12:00:60Z",
		"2026-04-10T12:00:00.Z",
		"2026-04-10T12:00:00.1234567890Z",
		"2026-04-10T12:00:00Z ",
		" 2026-04-10T12:00:00Z",
		"2026-04-10 12:00:00Z",
		"2026-04-10T12:00:00z",
	}
	for _, raw := range cases {
		want, wantErr := time.Parse(time.RFC3339Nano, raw)
		got, gotErr := ParseTimestamp(raw)
		if (gotErr != nil) != (wantErr != nil) {
			t.Errorf("ParseTimestamp(%q) err=%v, stdlib err=%v", raw, gotErr, wantErr)
			continue
		}
		if gotErr == nil && !got.Equal(want) {
			t.Errorf("ParseTimestamp(%q) = %v, stdlib = %v", raw, got, want)
		}
	}
}

// ValidCalendarDate and ParseCalendarDate accept only real Gregorian YYYY-MM-DD dates.
func TestCalendarDateValidation(t *testing.T) {
	valid := []string{"2026-04-19", "2024-02-29", "2000-02-29", "1999-12-31", "0001-01-01"}
	for _, raw := range valid {
		if !ValidCalendarDate(raw) {
			t.Errorf("ValidCalendarDate(%q) = false, want true", raw)
		}
		got, err := ParseCalendarDate(raw)
		if err != nil {
			t.Errorf("ParseCalendarDate(%q) unexpected err: %v", raw, err)
			continue
		}
		if got.Format("2006-01-02") != raw {
			t.Errorf("ParseCalendarDate(%q) formatted as %q", raw, got.Format("2006-01-02"))
		}
	}
	// ParseCalendarDate trims surrounding spaces, whereas ValidCalendarDate requires exact length.
	if ValidCalendarDate(" 2026-04-19 ") {
		t.Errorf("ValidCalendarDate should reject surrounding whitespace")
	}
	if _, err := ParseCalendarDate(" 2026-04-19 "); err != nil {
		t.Errorf("ParseCalendarDate should accept trimmed date: %v", err)
	}

	invalid := []string{"", "2026-4-19", "2025-02-29", "1900-02-29", "2026-04-31", "2026-00-01", "2026-13-01", "2026/04/19", "abcd-ef-gh"}
	for _, raw := range invalid {
		if ValidCalendarDate(raw) {
			t.Errorf("ValidCalendarDate(%q) = true, want false", raw)
		}
		if _, err := ParseCalendarDate(raw); err == nil {
			t.Errorf("ParseCalendarDate(%q) = nil err, want error", raw)
		}
	}
}

// ContainsFold matches strings.Contains(strings.ToLower(s), lowerQuery) across ASCII, mixed-case, and Unicode strings.
func TestContainsFoldMatchesStdlib(t *testing.T) {
	haystacks := []string{
		"",
		"Hello World",
		"PostgreSQL Migration",
		"后端开发工程师 Backend",
		"İstanbul City",
		"straße",
		"A",
		"abcDEF123",
	}
	queries := []string{
		"",
		"hello",
		"world",
		"sql",
		"migration",
		"backend",
		"后端",
		"工程师",
		"i̇stanbul",
		"straße",
		"def123",
		"notfound",
		"abcdefghijklmnop",
		"后端x",
	}
	for _, s := range haystacks {
		for _, q := range queries {
			lq := strings.ToLower(q)
			want := strings.Contains(strings.ToLower(s), lq)
			got := ContainsFold(s, lq)
			if got != want {
				t.Errorf("ContainsFold(%q, %q) = %v, want %v", s, lq, got, want)
			}
		}
	}
}
