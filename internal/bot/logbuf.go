package bot

import "sync"

// Logs keeps the most recent log output in memory so /logs can send it (the Go bot logs to stdout, there is no log file).
var Logs = &logBuffer{max: 1 << 20}

type logBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if len(l.buf) > l.max {
		l.buf = append([]byte(nil), l.buf[len(l.buf)-l.max:]...)
	}
	return len(p), nil
}

// Bytes returns a copy of the buffered log.
func (l *logBuffer) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.buf...)
}
