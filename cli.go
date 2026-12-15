package log

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
)

// CLI symbols for different log levels
const (
	symbolSuccess = "✓"
	symbolFailure = "✗"
	symbolWarning = "⚠"
	symbolInfo    = "•"
	symbolDebug   = "→"
)

// CLI colors (reuse from console)
const (
	colorGreen = "\033[32m"
)

// cliStyle is the symbol and color of a Success, Failure or Step line. It
// travels to the handler in the context, so the record still passes the level
// filter and any wrapping handler such as hooks.
type cliStyle struct {
	symbol string
	color  string
}

var (
	styleSuccess = cliStyle{symbol: symbolSuccess, color: colorGreen}
	styleFailure = cliStyle{symbol: symbolFailure, color: colorRed}
	styleStep    = cliStyle{symbol: symbolInfo, color: colorBlue}
)

type cliStyleKey struct{}

func withCLIStyle(style cliStyle) context.Context {
	return context.WithValue(context.Background(), cliStyleKey{}, style)
}

// cliHandler is a custom slog.Handler optimized for CLI output.
// It renders symbol-prefixed messages. Key=value fields are appended when
// useFields is true (controlled via WithCLIFields).
type cliHandler struct {
	writer       io.Writer
	mu           *sync.Mutex
	leveler      slog.Leveler
	useColors    bool
	useSymbols   bool
	useFields    bool
	config       *Config
	preformatted []byte
	groups       []string
}

// newCLIHandler creates a new CLI handler.
func newCLIHandler(w io.Writer, config *Config) *cliHandler {
	return &cliHandler{
		writer:     w,
		mu:         &sync.Mutex{},
		leveler:    config.leveler,
		useColors:  isTerminal(w),
		useSymbols: config.CLISymbols,
		useFields:  config.CLIFields,
		config:     config,
		groups:     []string{},
	}
}

// Enabled reports whether the handler handles records at the given level.
func (h *cliHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.leveler.Level()
}

// Handle formats and writes a log record in CLI style.
// Format: [symbol] message key=value key=value …
func (h *cliHandler) Handle(ctx context.Context, r slog.Record) error {
	buf := make([]byte, 0, 256)

	level := Level(r.Level)
	style, styled := ctx.Value(cliStyleKey{}).(cliStyle)
	if !styled {
		style = cliStyle{symbol: h.getSymbol(level), color: h.getColor(level)}
	}

	// Add symbol prefix (if enabled)
	if h.useSymbols {
		if h.useColors {
			buf = append(buf, style.color...)
			buf = append(buf, style.symbol...)
			buf = append(buf, colorReset...)
		} else {
			buf = append(buf, style.symbol...)
		}
		buf = append(buf, ' ')
	}

	// Message
	buf = append(buf, r.Message...)

	// Success, Failure and Step are message only.
	if h.useFields && !styled {
		buf = append(buf, h.preformatted...)
		r.Attrs(func(a slog.Attr) bool {
			buf = appendSpaced(buf, a, h.groups, h.useColors)
			return true
		})
	}

	// Add newline
	buf = append(buf, '\n')

	// Write
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.writer.Write(buf)
	return err
}

// getSymbol returns the appropriate symbol for a log level.
func (h *cliHandler) getSymbol(level Level) string {
	switch level {
	case TRACE:
		return symbolDebug
	case DEBUG:
		return symbolDebug
	case INFO:
		return symbolInfo
	case WARN:
		return symbolWarning
	case ERROR:
		return symbolFailure
	case FATAL:
		return symbolFailure
	default:
		return symbolInfo
	}
}

// getColor returns the appropriate color for a log level.
func (h *cliHandler) getColor(level Level) string {
	switch level {
	case TRACE:
		return colorGray
	case DEBUG:
		return colorBlue
	case INFO:
		return colorWhite
	case WARN:
		return colorYellow
	case ERROR:
		return colorRed
	case FATAL:
		return colorRed
	default:
		return colorWhite
	}
}

// WithAttrs returns a new handler with additional attributes.
func (h *cliHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	pre := append([]byte(nil), h.preformatted...)
	for _, a := range attrs {
		pre = appendSpaced(pre, a, h.groups, h.useColors)
	}

	return &cliHandler{
		writer:       h.writer,
		mu:           h.mu,
		leveler:      h.leveler,
		useColors:    h.useColors,
		useSymbols:   h.useSymbols,
		useFields:    h.useFields,
		config:       h.config,
		preformatted: pre,
		groups:       h.groups,
	}
}

// WithGroup returns a new handler with a group name.
func (h *cliHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	newGroups := make([]string, len(h.groups)+1)
	copy(newGroups, h.groups)
	newGroups[len(h.groups)] = name

	return &cliHandler{
		writer:       h.writer,
		mu:           h.mu,
		leveler:      h.leveler,
		useColors:    h.useColors,
		useSymbols:   h.useSymbols,
		useFields:    h.useFields,
		config:       h.config,
		preformatted: h.preformatted,
		groups:       newGroups,
	}
}

// NewCLILogger creates a logger optimized for CLI applications.
// It writes to stderr, disables timestamps, enables symbol prefixes, and
// appends structured key=value fields after the message by default.
//
// Defaults:
//   - Format:  FormatCLI
//   - Writer:  os.Stderr
//   - Level:   INFO
//   - Symbols: enabled (WithCLISymbols)
//   - Fields:  enabled (WithCLIFields(true))
//
// Example:
//
//	logger := log.NewCLILogger()
//	logger.Step("Building application")
//	logger.Info("processed", "count", 42)
//	logger.Success("Build complete")
//	logger.Failure("Push failed")
//
// Options can be provided to override defaults:
//
//	logger := log.NewCLILogger(
//	    log.WithLevel(log.DEBUG),
//	    log.WithCLIFields(false), // suppress key=value fields
//	)
func NewCLILogger(opts ...Option) *Logger {
	// Set CLI-friendly defaults
	defaults := []Option{
		WithFormat(FormatCLI),
		WithWriter(os.Stderr),
		WithoutTimestamp(),
		WithCLISymbols(),
		WithCLIFields(true),
		WithLevel(INFO),
	}

	// User options override defaults
	return New(append(defaults, opts...)...)
}
