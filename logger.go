package log

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"time"
)

// replaceAttr returns a ReplaceAttr function that names the TRACE and FATAL
// levels and, when dropTime is set, removes the time attribute.
func replaceAttr(dropTime bool) func([]string, slog.Attr) slog.Attr {
	return func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) > 0 {
			return a
		}
		switch a.Key {
		case slog.TimeKey:
			if dropTime {
				return slog.Attr{}
			}
		case slog.LevelKey:
			if l, ok := a.Value.Any().(slog.Level); ok && (Level(l) == TRACE || Level(l) == FATAL) {
				a.Value = slog.StringValue(Level(l).String())
			}
		}
		return a
	}
}

// Logger is the main logging type that wraps slog.Logger with enhanced features.
type Logger struct {
	slog   *slog.Logger
	level  Level
	format Format
	writer io.Writer
	fields []any
	hooks  []Hook
	config *Config
	out    *output
	mu     sync.RWMutex
}

// Config holds the configuration for a Logger.
type Config struct {
	leveler          slog.Leveler // Minimum log level (supports dynamic levels via slog.LevelVar)
	Format           Format
	Writer           io.Writer
	TimestampFormat  string
	DisableTimestamp bool
	ShowCaller       bool
	CallerSkip       int
	DefaultFields    []any
	EnableStackTrace Level // Show stack trace for this level and above
	stackTrace       bool  // set by WithStackTrace; EnableStackTrace's zero value is INFO

	// Rotation settings
	Rotation *RotationConfig

	// Sampling settings
	Sampling *SamplingConfig

	// Buffer settings
	Buffer *BufferConfig

	// Multiple writers
	Writers []io.Writer

	// Hooks
	Hooks []Hook

	// CLI settings
	CLISymbols bool // Enable symbol prefixes for CLI format
	CLIFields  bool // Render key=value fields in CLI format; opt-in via WithCLIFields(true) or NewCLILogger
}

// Level returns the current minimum log level.
// This method allows checking the current level even when using dynamic levels.
func (c *Config) Level() Level {
	if c.leveler == nil {
		return INFO
	}
	return Level(c.leveler.Level())
}

// RotationConfig holds log rotation settings.
type RotationConfig struct {
	MaxSize    int  // Maximum size in MB before rotation
	MaxBackups int  // Maximum number of old log files to retain
	MaxAge     int  // Maximum days to retain old log files
	Compress   bool // Whether to compress rotated files
}

// SamplingConfig holds sampling settings. Records at ERROR or above are always
// written and do not count; negative values behave as 0.
type SamplingConfig struct {
	First      int // Log first N messages
	Thereafter int // Then log every Nth message
}

// BufferConfig holds buffering settings.
type BufferConfig struct {
	Size          int           // Buffer size in bytes
	FlushInterval time.Duration // Auto-flush interval
}

// Option is a function that configures a Logger.
type Option func(*Config)

// WithLevel sets the minimum log level.
// Accepts slog.Leveler interface, supporting:
//   - Static levels: log.DEBUG, log.INFO, etc.
//   - slog levels: slog.LevelDebug, slog.LevelInfo, etc.
//   - Dynamic levels: &slog.LevelVar{} (can be changed at runtime)
//
// Example with static level:
//
//	logger := log.New(log.WithLevel(log.DEBUG))
//
// Example with dynamic level:
//
//	logLevel := &slog.LevelVar{}
//	logLevel.Set(slog.LevelInfo)
//	logger := log.New(log.WithLevel(logLevel))
//	// Later: logLevel.Set(slog.LevelDebug)
func WithLevel(leveler slog.Leveler) Option {
	return func(c *Config) {
		if leveler != nil {
			c.leveler = leveler
		}
	}
}

// WithFormat sets the output format.
func WithFormat(format Format) Option {
	return func(c *Config) {
		c.Format = format
	}
}

// WithWriter sets the output writer.
func WithWriter(w io.Writer) Option {
	return func(c *Config) {
		c.Writer = w
	}
}

// WithWriters sets multiple output writers (fan-out).
func WithWriters(writers ...io.Writer) Option {
	return func(c *Config) {
		c.Writers = writers
	}
}

// WithTimestampFormat sets the timestamp format.
func WithTimestampFormat(format string) Option {
	return func(c *Config) {
		c.TimestampFormat = format
	}
}

// WithoutTimestamp disables timestamp output in logs.
func WithoutTimestamp() Option {
	return func(c *Config) {
		c.DisableTimestamp = true
	}
}

// WithCaller enables caller information.
func WithCaller() Option {
	return func(c *Config) {
		c.ShowCaller = true
	}
}

// WithCallerSkip sets the number of stack frames to skip for caller info.
func WithCallerSkip(skip int) Option {
	return func(c *Config) {
		c.CallerSkip = skip
	}
}

// WithDefaultFields adds default fields to all log messages.
func WithDefaultFields(args ...any) Option {
	return func(c *Config) {
		c.DefaultFields = append(c.DefaultFields, args...)
	}
}

// WithStackTrace adds a "stacktrace" attribute to every record at level or
// above. Its value is the stack of the logging goroutine, including the
// logger's own frames. In the console, CLI and text formats it is printed as
// one quoted value with escaped newlines; the CLI format shows fields only
// with WithCLIFields(true) or NewCLILogger. The stack is captured before
// sampling decides, so with WithSampling a dropped record below ERROR still
// pays for it.
func WithStackTrace(level Level) Option {
	return func(c *Config) {
		c.EnableStackTrace = level
		c.stackTrace = true
	}
}

// WithRotation configures log rotation. It applies when the writer is a
// regular file (*os.File); any other writer is used as is. The logger takes
// ownership of that file: on rotation it is closed, renamed and reopened by
// path, so the caller must not write to or rely on its own handle afterwards.
func WithRotation(maxSize, maxBackups, maxAge int, compress bool) Option {
	return func(c *Config) {
		c.Rotation = &RotationConfig{
			MaxSize:    maxSize,
			MaxBackups: maxBackups,
			MaxAge:     maxAge,
			Compress:   compress,
		}
	}
}

// WithSampling configures log sampling of records below ERROR: the first
// `first` are written, then every `thereafter`-th (none if 0). Records at ERROR
// or above are always written and do not count. Hooks see every record.
func WithSampling(first, thereafter int) Option {
	return func(c *Config) {
		c.Sampling = &SamplingConfig{
			First:      first,
			Thereafter: thereafter,
		}
	}
}

// WithBuffer configures buffered writing. Output is flushed on the interval,
// after every record at ERROR or above, and by Logger.Flush. Call
// Logger.Close before the program exits.
func WithBuffer(size int, flushInterval time.Duration) Option {
	return func(c *Config) {
		c.Buffer = &BufferConfig{
			Size:          size,
			FlushInterval: flushInterval,
		}
	}
}

// WithHook adds a hook to this logger.
func WithHook(hook Hook) Option {
	return func(c *Config) {
		c.Hooks = append(c.Hooks, hook)
	}
}

// output holds the writer wrappers buildHandler created, so they can be
// flushed and closed. Writers the caller supplied are never closed, except a
// file WithRotation took ownership of.
type output struct {
	buffer   *bufferedWriter // nil without WithBuffer
	rotation *rotatingWriter // nil without WithRotation on a regular file
	sampler  *sampler        // nil without WithSampling
}

// Close flushes and stops the buffer, then closes the rotating writer, so
// buffered bytes reach the file before it is closed.
func (o *output) Close() error {
	var err error
	if o.buffer != nil {
		err = o.buffer.Close()
	}
	if o.rotation != nil {
		err = errors.Join(err, o.rotation.Close())
	}
	return err
}

// Flush writes any buffered output.
func (o *output) Flush() error {
	if o.buffer == nil {
		return nil
	}
	return o.buffer.Flush()
}

// buildHandler constructs a fully-configured slog.Handler from Config.
// It applies writer wrappers (rotation, buffering), creates the
// appropriate handler based on Format, and applies hook wrappers if configured.
func buildHandler(config *Config) *hookHandler {
	out := &output{}
	if config.Sampling != nil {
		out.sampler = newSampler(config.Sampling)
	}

	// Determine the writer
	var writer io.Writer
	if len(config.Writers) > 1 {
		writer = &multiWriter{writers: config.Writers}
	} else if len(config.Writers) == 1 {
		writer = config.Writers[0]
	} else {
		writer = config.Writer
	}

	// Apply rotation if configured
	if config.Rotation != nil {
		writer = newRotatingWriter(writer, config.Rotation)
		out.rotation, _ = writer.(*rotatingWriter)
	}

	// Apply buffering if configured
	if config.Buffer != nil {
		out.buffer = newBufferedWriter(writer, config.Buffer)
		writer = out.buffer
	}

	// Create the appropriate handler
	var handler slog.Handler
	switch config.Format {
	case FormatJSON:
		opts := &slog.HandlerOptions{
			Level:       config.leveler,
			AddSource:   config.ShowCaller,
			ReplaceAttr: replaceAttr(config.DisableTimestamp),
		}
		handler = slog.NewJSONHandler(writer, opts)
	case FormatText:
		opts := &slog.HandlerOptions{
			Level:       config.leveler,
			AddSource:   config.ShowCaller,
			ReplaceAttr: replaceAttr(config.DisableTimestamp),
		}
		handler = slog.NewTextHandler(writer, opts)
	case FormatConsole:
		handler = newConsoleHandler(writer, config)
	case FormatCLI:
		handler = newCLIHandler(writer, config)
	default:
		handler = newConsoleHandler(writer, config)
	}

	// Always wrap: global hooks may be registered after this handler is built.
	return &hookHandler{
		handler:    handler,
		hooks:      config.Hooks,
		out:        out,
		stackTrace: config.stackTrace,
		stackLevel: config.EnableStackTrace.ToSlogLevel(),
	}
}

// New creates a new Logger with the given options.
func New(opts ...Option) *Logger {
	// Create default config
	config := &Config{
		leveler:         getDefaultLevel(),
		Format:          getDefaultFormat(),
		Writer:          os.Stderr,
		TimestampFormat: time.RFC3339,
		CallerSkip:      2,
		DefaultFields:   []any{},
		Hooks:           []Hook{},
		CLIFields:       false,
	}

	// Apply options
	for _, opt := range opts {
		opt(config)
	}

	// Build the handler
	hook := buildHandler(config)

	// Determine the writer for Logger struct
	var writer io.Writer
	if len(config.Writers) > 1 {
		writer = &multiWriter{writers: config.Writers}
	} else if len(config.Writers) == 1 {
		writer = config.Writers[0]
	} else {
		writer = config.Writer
	}

	// Create the slog logger
	slogLogger := slog.New(hook)

	// Add default fields if any
	if len(config.DefaultFields) > 0 {
		slogLogger = slogLogger.With(config.DefaultFields...)
	}

	return &Logger{
		slog:   slogLogger,
		level:  config.Level(),
		format: config.Format,
		writer: writer,
		fields: config.DefaultFields,
		hooks:  config.Hooks,
		config: config,
		out:    hook.out,
	}
}

// Deprecated: Use NewHandler instead.
func NewSlogHandler(opts ...Option) slog.Handler {
	return NewHandler(opts...)
}

// NewHandler creates a fully-configured slog.Handler with the given options.
// This allows using the package's enhanced features (rotation, sampling, console
// formatting, hooks) while maintaining a pure slog-based workflow.
//
// All options that work with New() also work with NewHandler(), including:
//   - WithLevel, WithFormat, WithWriter
//   - WithRotation, WithSampling, WithBuffer
//   - WithHook, WithCaller, WithoutTimestamp
//   - WithDefaultFields (applied via handler.WithAttrs)
//
// Example usage:
//
//	handler := log.NewHandler(
//	    log.WithLevel(log.DEBUG),
//	    log.WithFormat(log.FormatJSON),
//	    log.WithDefaultFields("service", "api", "version", "1.0"),
//	)
//	logger := slog.New(handler)
//	logger.Info("using slog with enhanced handler")
//
// When WithBuffer or WithRotation is configured, the returned handler implements
// io.Closer and has a Flush() error method; call Close before the program exits.
func NewHandler(opts ...Option) slog.Handler {
	// Create default config
	config := &Config{
		leveler:         getDefaultLevel(),
		Format:          getDefaultFormat(),
		Writer:          os.Stderr,
		TimestampFormat: time.RFC3339,
		CallerSkip:      2,
		DefaultFields:   []any{},
		Hooks:           []Hook{},
		CLIFields:       false,
	}

	// Apply options
	for _, opt := range opts {
		opt(config)
	}

	// Build the handler
	var handler slog.Handler = buildHandler(config)

	// Apply default fields to handler if configured
	if len(config.DefaultFields) > 0 {
		var attrs []slog.Attr
		for i := 0; i < len(config.DefaultFields); i += 2 {
			if i+1 < len(config.DefaultFields) {
				key, ok := config.DefaultFields[i].(string)
				if !ok {
					// Convert non-string keys to string
					key = slog.AnyValue(config.DefaultFields[i]).String()
				}
				value := config.DefaultFields[i+1]
				attrs = append(attrs, slog.Any(key, value))
			}
		}
		if len(attrs) > 0 {
			handler = handler.WithAttrs(attrs)
		}
	}

	return handler
}

// Slog returns the underlying *slog.Logger for compatibility.
func (l *Logger) Slog() *slog.Logger {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.slog
}

// WithFields creates a new logger with additional fields.
// This follows the immutable pattern - returns a new instance.
func (l *Logger) WithFields(args ...any) *Logger {
	l.mu.RLock()
	defer l.mu.RUnlock()

	newFields := make([]any, len(l.fields)+len(args))
	copy(newFields, l.fields)
	copy(newFields[len(l.fields):], args)

	return &Logger{
		slog:   l.slog.With(args...),
		level:  l.level,
		format: l.format,
		writer: l.writer,
		fields: newFields,
		hooks:  l.hooks,
		config: l.config,
		out:    l.out,
	}
}

// Flush writes any buffered output. It returns nil when the logger has no buffer.
func (l *Logger) Flush() error {
	return l.out.Flush()
}

// Close flushes buffered output and waits for background compression of rotated
// files. Call it before the program exits when WithBuffer or WithRotation is
// used. It is safe to call more than once, and the logger remains usable:
// buffered output is then written through and a rotating log is reopened.
func (l *Logger) Close() error {
	return l.out.Close()
}

// IsLevelEnabled returns true if the given level is enabled.
// This checks against the current log level, which may be dynamic.
func (l *Logger) IsLevelEnabled(level Level) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return level.Level() >= l.config.leveler.Level()
}

// log is the internal logging function that handles all levels.
func (l *Logger) log(ctx context.Context, level Level, msg string, args ...any) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if !l.IsLevelEnabled(level) {
		return
	}

	// Get caller information if needed
	var pcs [1]uintptr
	if l.config.ShowCaller {
		runtime.Callers(l.config.CallerSkip+1, pcs[:])
	}

	// Create record
	r := slog.NewRecord(time.Now(), level.ToSlogLevel(), msg, pcs[0])
	r.Add(args...)

	// Handle the record
	_ = l.slog.Handler().Handle(ctx, r)

	// If this is a FATAL level, call exit handler
	if level == FATAL {
		_ = l.Flush()
		getExitHandler()(1)
	}
}

// Trace logs at TRACE level.
func (l *Logger) Trace(msg string, args ...any) {
	l.log(context.Background(), TRACE, msg, args...)
}

// Debug logs at DEBUG level.
func (l *Logger) Debug(msg string, args ...any) {
	l.log(context.Background(), DEBUG, msg, args...)
}

// Info logs at INFO level.
func (l *Logger) Info(msg string, args ...any) {
	l.log(context.Background(), INFO, msg, args...)
}

// Warn logs at WARN level.
func (l *Logger) Warn(msg string, args ...any) {
	l.log(context.Background(), WARN, msg, args...)
}

// Error logs at ERROR level.
func (l *Logger) Error(msg string, args ...any) {
	l.log(context.Background(), ERROR, msg, args...)
}

// Fatal logs at FATAL level and then exits.
func (l *Logger) Fatal(msg string, args ...any) {
	l.log(context.Background(), FATAL, msg, args...)
}

// Success logs a success message (CLI-friendly, message only).
// This is intended for CLI applications to indicate successful operations.
// When using FormatCLI, it renders with a green checkmark symbol.
// It logs at INFO level, so it is filtered and passed to hooks like Info.
//
// Example:
//
//	logger.Success("Deployment completed successfully")
func (l *Logger) Success(msg string) {
	l.log(withCLIStyle(styleSuccess), INFO, msg)
}

// Failure logs a failure message (CLI-friendly, message only).
// This is intended for CLI applications to indicate failed operations.
// When using FormatCLI, it renders with a red X symbol.
// It logs at ERROR level, so it is filtered and passed to hooks like Error.
//
// Example:
//
//	logger.Failure("Deployment failed")
func (l *Logger) Failure(msg string) {
	l.log(withCLIStyle(styleFailure), ERROR, msg)
}

// Step logs a step/progress message (CLI-friendly, message only).
// This is intended for CLI applications to indicate progress or steps.
// When using FormatCLI, it renders with a blue bullet symbol.
// It logs at INFO level, so it is filtered and passed to hooks like Info.
//
// Example:
//
//	logger.Step("Building application...")
func (l *Logger) Step(msg string) {
	l.log(withCLIStyle(styleStep), INFO, msg)
}

// Writer returns an io.Writer that writes to the logger at the given level.
func (l *Logger) Writer(level Level) io.Writer {
	return &logWriter{
		logger: l,
		level:  level,
	}
}

// logWriter is an io.Writer that writes to a Logger at a specific level.
type logWriter struct {
	logger *Logger
	level  Level
}

func (w *logWriter) Write(p []byte) (n int, err error) {
	w.logger.log(context.Background(), w.level, string(p))
	return len(p), nil
}

// multiWriter writes to multiple writers simultaneously.
type multiWriter struct {
	writers []io.Writer
}

func (mw *multiWriter) Write(p []byte) (n int, err error) {
	for _, w := range mw.writers {
		n, err = w.Write(p)
		if err != nil {
			return n, err
		}
	}
	return len(p), nil
}

// hookHandler wraps a handler and calls the global hooks, then the logger's
// own hooks, before logging.
type hookHandler struct {
	handler slog.Handler
	hooks   []Hook
	out     *output

	stackTrace bool
	stackLevel slog.Level

	// State from WithAttrs and WithGroup, so entries carry the logger's fields.
	fields []any
	err    error
	prefix string
}

// Flush writes any buffered output.
func (h *hookHandler) Flush() error {
	return h.out.Flush()
}

// Close flushes buffered output and waits for background compression of rotated
// files. It is safe to call more than once.
func (h *hookHandler) Close() error {
	return h.out.Close()
}

func (h *hookHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.handler.Enabled(ctx, level)
}

func (h *hookHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.stackTrace && r.Level >= h.stackLevel {
		r = r.Clone()
		// ponytail: whole goroutine stack including the logger's frames; trim them if anyone minds.
		r.AddAttrs(slog.String("stacktrace", string(debug.Stack())))
	}

	global := getGlobalHooks()
	if len(global)+len(h.hooks) == 0 {
		return h.handleAndFlush(ctx, r)
	}

	entry := &Entry{
		Level:   Level(r.Level),
		Message: r.Message,
		Time:    r.Time,
		Fields:  append([]any{}, h.fields...),
		Error:   h.err,
	}
	r.Attrs(func(a slog.Attr) bool {
		h.addField(entry, a)
		return true
	})

	for _, hooks := range [][]Hook{global, h.hooks} {
		for _, hook := range hooks {
			if err := hook(entry); err != nil {
				return err
			}
		}
	}

	return h.handleAndFlush(ctx, r)
}

// handleAndFlush passes r to the wrapped handler, unless sampling drops it, and
// flushes the buffer when r is at ERROR or above.
func (h *hookHandler) handleAndFlush(ctx context.Context, r slog.Record) error {
	if h.out.sampler != nil && r.Level < slog.LevelError && !h.out.sampler.allow() {
		return nil
	}
	err := h.handler.Handle(ctx, r)
	if r.Level >= slog.LevelError {
		err = errors.Join(err, h.out.Flush())
	}
	return err
}

// addField appends a to the entry, qualifying its key with the open groups.
func (h *hookHandler) addField(entry *Entry, a slog.Attr) {
	entry.Fields = append(entry.Fields, h.prefix+a.Key, a.Value.Any())
	if a.Key == "error" {
		if err, ok := a.Value.Any().(error); ok {
			entry.Error = err
		}
	}
}

func (h *hookHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	entry := &Entry{Fields: slices.Clip(h.fields), Error: h.err}
	for _, a := range attrs {
		h.addField(entry, a)
	}

	next := *h
	next.handler = h.handler.WithAttrs(attrs)
	next.fields, next.err = entry.Fields, entry.Error
	return &next
}

func (h *hookHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	next := *h
	next.handler = h.handler.WithGroup(name)
	next.prefix = h.prefix + name + "."
	return &next
}
