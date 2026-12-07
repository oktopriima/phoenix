package logger

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const dateLayout = "2006-01-02"

// DailyWriter is an io.Writer that writes to a new file each day.
// For filename "app.log" it writes to dir/app-2006-01-02.log.
type DailyWriter struct {
	dir  string
	base string
	ext  string
	now  func() time.Time

	mu   sync.Mutex
	date string
	file *os.File
}

func NewDailyWriter(dir, filename string) (*DailyWriter, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	ext := filepath.Ext(filename)
	w := &DailyWriter{
		dir:  dir,
		base: strings.TrimSuffix(filename, ext),
		ext:  ext,
		now:  time.Now,
	}

	// open today's file up front so a bad path fails at startup, not on first write
	if err := w.rotate(w.now().Format(dateLayout)); err != nil {
		return nil, err
	}

	return w, nil
}

func (w *DailyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if date := w.now().Format(dateLayout); date != w.date {
		if err := w.rotate(date); err != nil {
			return 0, err
		}
	}

	return w.file.Write(p)
}

func (w *DailyWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		return nil
	}

	err := w.file.Close()
	w.file = nil
	return err
}

// rotate must be called with w.mu held (or before w is shared).
func (w *DailyWriter) rotate(date string) error {
	name := filepath.Join(w.dir, w.base+"-"+date+w.ext)
	f, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}

	if w.file != nil {
		_ = w.file.Close()
	}

	w.file = f
	w.date = date
	return nil
}
