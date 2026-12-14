package log

import (
	"bufio"
	"errors"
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
	closed   bool
	done     sync.WaitGroup
	once     sync.Once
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
		bw.done.Go(bw.autoFlush)
	}

	return bw
}

// Write writes data to the buffer.
func (bw *bufferedWriter) Write(p []byte) (int, error) {
	bw.mu.Lock()
	defer bw.mu.Unlock()

	n, err := bw.buffer.Write(p)
	if bw.closed {
		err = errors.Join(err, bw.buffer.Flush())
	}
	return n, err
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

// Close stops the flush goroutine and flushes the buffer. Later writes are
// flushed immediately. It is safe to call more than once.
func (bw *bufferedWriter) Close() error {
	bw.once.Do(func() {
		if bw.ticker != nil {
			bw.ticker.Stop()
		}
		close(bw.stopChan)
		bw.done.Wait()

		bw.mu.Lock()
		bw.closed = true
		bw.mu.Unlock()
	})

	return bw.Flush()
}
