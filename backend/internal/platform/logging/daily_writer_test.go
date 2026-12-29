package logging

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDailyWriterRotatesAtDateChange(t *testing.T) {
	dir := t.TempDir()
	w, err := NewDailyWriter(dir, "api", time.Local)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	now := time.Date(2026, 10, 5, 23, 59, 0, 0, time.Local)
	w.now = func() time.Time { return now }
	if _, err := w.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	if _, err := w.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"api-2026-10-05.jsonl": "first\n", "api-2026-10-06.jsonl": "second\n"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
}
