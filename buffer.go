package log

import (
	"bufio"
	"io"
	"sync"
	"time"
)

// bufferedWriter implements buffered writing with auto-flush.
type bufferedWriter struct {
	writer   io.Writer
	config   *BufferConfig
	buffer   *bufio.Writer
	ticker   *time.Ticker
	mu       sync.Mutex
	stopChan chan struct{}
}

// newBufferedWriter creates a new buffered writer.
func newBufferedWriter(w io.Writer, config *BufferConfig) *bufferedWriter {
	bw := &bufferedWriter{
		writer:   w,
		config:   config,
		buffer:   bufio.NewWriterSize(w, config.Size),
		stopChan: make(chan struct{}),
	}

	// Start auto-flush ticker if interval is set
	if config.FlushInterval > 0 {
		bw.ticker = time.NewTicker(config.FlushInterval)
		go bw.autoFlush()
	}

	return bw
}

// Write writes data to the buffer.
func (bw *bufferedWriter) Write(p []byte) (int, error) {
	bw.mu.Lock()
	defer bw.mu.Unlock()

	return bw.buffer.Write(p)
}

// autoFlush periodically flushes the buffer.
func (bw *bufferedWriter) autoFlush() {
	for {
		select {
		case <-bw.ticker.C:
			bw.mu.Lock()
			_ = bw.buffer.Flush()
			bw.mu.Unlock()
		case <-bw.stopChan:
			return
		}
	}
}

// Flush flushes the buffer.
func (bw *bufferedWriter) Flush() error {
	bw.mu.Lock()
	defer bw.mu.Unlock()
	return bw.buffer.Flush()
}

// Close closes the buffered writer.
func (bw *bufferedWriter) Close() error {
	if bw.ticker != nil {
		bw.ticker.Stop()
	}
	close(bw.stopChan)

	bw.mu.Lock()
	defer bw.mu.Unlock()
	return bw.buffer.Flush()
}
