package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DailyWriter appends to one file per local calendar day.
type DailyWriter struct {
	mu     sync.Mutex
	dir    string
	prefix string
	now    func() time.Time
	date   string
	file   *os.File
}

func NewDailyWriter(dir, prefix string, location *time.Location) (*DailyWriter, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	w := &DailyWriter{dir: dir, prefix: prefix, now: func() time.Time { return time.Now().In(location) }}
	if err := w.rotate(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *DailyWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if current := w.now().Format(time.DateOnly); current != w.date {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	return w.file.Write(data)
}

func (w *DailyWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	return w.file.Close()
}

func (w *DailyWriter) rotate() error {
	date := w.now().Format(time.DateOnly)
	file, err := os.OpenFile(filepath.Join(w.dir, w.prefix+"-"+date+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open daily log: %w", err)
	}
	previous := w.file
	w.file, w.date = file, date
	if previous != nil {
		_ = previous.Close()
	}
	return nil
}
