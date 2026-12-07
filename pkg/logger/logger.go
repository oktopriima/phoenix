package logger

import (
	"io"
	"log"
	"os"
)

// Setup redirects the standard logger (log.Printf, log.Println, log.Fatal, ...)
// to both stdout and a daily file in dir. The returned writer should be closed on shutdown.
func Setup(dir, filename string) (*DailyWriter, error) {
	if filename == "" {
		filename = "app.log"
	}

	w, err := NewDailyWriter(dir, filename)
	if err != nil {
		return nil, err
	}

	log.SetOutput(io.MultiWriter(os.Stdout, w))
	return w, nil
}
