package dns

import (
	"testing"
	"time"
)

func TestParseTimeFlexible(t *testing.T) {
	// "2027-01-15 00:00:00.000Z" is the format PocketBase uses to store date fields.
	cases := []struct {
		input string
		want  time.Time
	}{
		{"2027-01-15 00:00:00.000Z", time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)},
		{"2027-01-15T00:00:00.000Z", time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)},
		{"2027-01-15T08:00:00+08:00", time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)},
		{"2026-12-24 12:00", time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)},
		{"2026-12-24", time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, ok := parseTimeFlexible(tc.input)
		if !ok {
			t.Fatalf("parseTimeFlexible(%q) failed", tc.input)
		}
		if !got.Equal(tc.want) {
			t.Fatalf("parseTimeFlexible(%q) = %s, want %s", tc.input, got, tc.want)
		}
	}
	if _, ok := parseTimeFlexible(""); ok {
		t.Fatal("parseTimeFlexible(\"\") should fail")
	}
	if _, ok := parseTimeFlexible("not-a-date"); ok {
		t.Fatal("parseTimeFlexible(\"not-a-date\") should fail")
	}
}
