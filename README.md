# log

[![Go Reference](https://pkg.go.dev/badge/github.com/alexjoedt/log.svg)](https://pkg.go.dev/github.com/alexjoedt/log)
[![Go Report Card](https://goreportcard.com/badge/github.com/alexjoedt/log)](https://goreportcard.com/report/github.com/alexjoedt/log)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A production-ready logging package for Go that wraps `log/slog` with enhanced features and a developer-friendly API.

## Features

✨ **Beautiful Console Output** - Auto-detects TTY with color-coded log levels  
📊 **Multiple Formats** - Console, JSON, Text, and CLI formats  
🎯 **Six Log Levels** - TRACE, DEBUG, INFO, WARN, ERROR, FATAL  
🔧 **Functional Options API** - Intuitive configuration with option functions  
🔄 **Log Rotation** - Automatic rotation by size, age, and backup count  
📦 **Buffered Writing** - Configurable buffering with auto-flush  
🎣 **Hooks System** - Pre-log hooks for integration (Sentry, metrics, etc.)  
🎲 **Sampling** - Control log volume with smart sampling  
🧪 **Testing Support** - Built-in test logger with capture hooks  
🚀 **Low Cost per Call** - A disabled level costs about 24 ns and no allocations  
🔌 **Context Integration** - First-class context.Context support  
🌍 **Environment Config** - Configure via environment variables  
🔥 **Dynamic Log Levels** - Change levels at runtime without restart (slog.Leveler support)  

## Installation

```bash
go get github.com/alexjoedt/log
```

Requires Go 1.26 or later.

## Quick Start

```go
package main

import "github.com/alexjoedt/log"

func main() {
    // Use package-level functions with sensible defaults
    log.Info("application started")
    log.Debug("processing", "count", 42)
    log.Error("something failed", "error", err)
}
```

## Usage

### Basic Logging

```go
// Package-level functions (uses default logger)
log.Trace("very detailed trace")
log.Debug("debug information")
log.Info("informational message")
log.Warn("warning message")
log.Error("error occurred", "error", err)
log.Fatal("critical failure") // logs and exits with code 1
```

### Creating Custom Loggers

```go
// Create a custom logger with options
logger := log.New(
    log.WithLevel(log.DEBUG),
    log.WithFormat(log.FormatJSON),
    log.WithDefaultFields("service", "api", "version", "1.0.0"),
)

// Set as default
log.SetDefault(logger)
```

### Log Levels

The package supports six log levels in order of severity:

| Level | Value | Description |
|-------|-------|-------------|
| TRACE | -8 | Very detailed trace information |
| DEBUG | -4 | Debug information for developers |
| INFO | 0 | General informational messages |
| WARN | 4 | Warning messages |
| ERROR | 8 | Error conditions |
| FATAL | 12 | Fatal errors (logs and exits) |

```go
// Check if level is enabled (avoid expensive operations)
if log.IsDebugEnabled() {
    log.Debug("expensive data", "dump", computeExpensiveValue())
}
```

### Dynamic Log Levels

Change log levels at runtime without restarting your application - perfect for production debugging:

```go
// Create a dynamic log level using slog.LevelVar
logLevel := &slog.LevelVar{}
logLevel.Set(slog.LevelInfo)

logger := log.New(
    log.WithLevel(logLevel),  // Pass the LevelVar
    log.WithFormat(log.FormatJSON),
)

// Later, change the level dynamically (e.g., via HTTP endpoint or signal)
logLevel.Set(slog.LevelDebug)  // Now DEBUG logs will appear!
```

**Production use case - HTTP endpoint to change level:**

```go
logLevel := &slog.LevelVar{}
logLevel.Set(slog.LevelInfo)
logger := log.New(log.WithLevel(logLevel))

http.HandleFunc("/admin/loglevel", func(w http.ResponseWriter, r *http.Request) {
    level := r.URL.Query().Get("level")
    switch level {
    case "debug":
        logLevel.Set(slog.LevelDebug)
    case "info":
        logLevel.Set(slog.LevelInfo)
    case "warn":
        logLevel.Set(slog.LevelWarn)
    case "error":
        logLevel.Set(slog.LevelError)
    }
    fmt.Fprintf(w, "Log level changed to %s", level)
})
```

**Why dynamic levels?**
- 🐛 Enable debug logging in production without restart
- 🔍 Troubleshoot issues in real-time
- 📉 Reduce log volume during normal operation
- ⚡ Zero downtime log level changes

See [examples/dynamic_level](examples/dynamic_level/) for a complete example with signal handlers.

### slog.Leveler Support

The package fully supports Go's `slog.Leveler` interface:

```go
// Static levels (backward compatible)
logger := log.New(log.WithLevel(log.DEBUG))

// slog levels
logger := log.New(log.WithLevel(slog.LevelDebug))

// Dynamic levels
logLevel := &slog.LevelVar{}
logger := log.New(log.WithLevel(logLevel))

// Our Level type implements slog.Leveler
var _ slog.Leveler = log.Level(0)
```

### Output Formats

#### Console Format (default)

Human-readable format with the level padded to five characters. Color-coded levels appear only when the writer is a terminal:

```
2024-10-03T10:15:30Z INFO  application started service=api version=1.0
2024-10-03T10:15:31Z ERROR database connection failed service=api version=1.0 error="connection timeout"
2024-10-03T10:15:32Z WARN  slow query service=api version=1.0 query="SELECT * FROM users" took=1.5s
```

Fields are printed as `key=value`. A key or value is quoted when it is empty or contains a space, `=`, a quote, or a non-printable character. Group fields print as `group.key=value`.

#### JSON Format

Structured JSON for production and log aggregators:

```json
{"time":"2024-10-03T10:15:30.654293575Z","level":"INFO","msg":"application started","service":"api","version":"1.0"}
{"time":"2024-10-03T10:15:31.654402248Z","level":"ERROR","msg":"database connection failed","service":"api","version":"1.0","error":"connection timeout"}
```

#### Text Format

Plain key=value format:

```
time=2024-10-03T10:15:30.654Z level=INFO msg="application started" service=api version=1.0
```

#### CLI Format

Message-only output for command-line tools: no timestamp and no level. `NewCLILogger` writes to stderr and enables symbol prefixes and fields:

```go
logger := log.NewCLILogger()
logger.Step("Building application")
logger.Info("processed", "count", 42)
logger.Warn("disk almost full")
logger.Success("Build complete")
logger.Failure("Push failed")
```

```
• Building application
• processed count=42
⚠ disk almost full
✓ Build complete
✗ Push failed
```

`Success` and `Step` log at INFO and `Failure` logs at ERROR, so level filtering and hooks apply as for `Info` and `Error`. These three print the message only, never fields.

With plain `WithFormat(log.FormatCLI)`, fields and symbols are off and a line is the message only. Add `WithCLIFields(true)` to print fields and `WithCLISymbols()` to print symbols. See [examples/cli](examples/cli/).

### Adding Context Fields

```go
// Create logger with default fields
logger := log.New(
    log.WithDefaultFields("app", "myapp", "env", "prod"),
)

// Add fields to specific logger instance (immutable pattern)
requestLogger := logger.WithFields(
    "request_id", uuid.New(),
    "user_id", 12345,
)

requestLogger.Info("processing request")
// Output includes: app=myapp env=prod request_id=... user_id=12345
```

### Timestamp Configuration

By default, the console format prints timestamps in RFC3339 format. The JSON and text formats use slog's own time format, which includes fractional seconds. The CLI format prints no timestamp.

`WithTimestampFormat` takes a Go time layout and applies to the console format only. `WithoutTimestamp` works for all formats.

```go
// Custom timestamp layout (console format only)
logger := log.New(
    log.WithTimestampFormat(time.RFC3339Nano),
)

// Disable timestamps completely (works for all formats)
logger := log.New(
    log.WithoutTimestamp(),
)
```

**Example output without timestamps:**

```
Console: INFO  application started service=api
JSON:    {"level":"INFO","msg":"application started","service":"api"}
Text:    level=INFO msg="application started" service=api
```

See [examples/no_timestamp](examples/no_timestamp/).

### Configuration Options

#### Option Functions

```go
logger := log.New(
    log.WithLevel(log.DEBUG),                    // Set minimum log level
    log.WithFormat(log.FormatJSON),              // Set output format
    log.WithWriter(os.Stdout),                   // Set output writer
    log.WithTimestampFormat(time.RFC3339Nano),   // Custom timestamp format
    log.WithoutTimestamp(),                      // Disable timestamp output
    log.WithCaller(),                            // Enable caller info (file:line)
    log.WithCallerSkip(2),                       // Adjust caller depth (default 2)
    log.WithStackTrace(log.ERROR),               // Add a stack trace to records at ERROR and above
    log.WithDefaultFields("key", "value"),       // Add default fields
)
```

`WithCallerSkip` matters only when you wrap the logger in your own helper: add one for each extra frame so the caller shown is the helper's caller. It has no effect on `NewHandler`, where slog finds the caller.

`WithStackTrace` adds a `stacktrace` field holding the stack of the logging goroutine, including the logger's own frames.

#### Environment Variables

`LOG_LEVEL` and `LOG_FORMAT` apply to every logger created with `New` or `NewHandler`, including the default logger, unless you pass `WithLevel` or `WithFormat`. The other variables apply only to a logger created with `FromEnv`:

```bash
export LOG_LEVEL=debug              # trace, debug, info, warn, error, fatal (default: info)
export LOG_FORMAT=json              # console, json, text, cli (default: console)
export LOG_CALLER=true              # Enable caller information
export LOG_CALLER_SKIP=2            # Adjust caller depth
export LOG_TIMESTAMP_FORMAT=2006-01-02T15:04:05Z07:00 # Go time layout (console format only)
```

```go
// Create logger from environment
logger := log.FromEnv()
```

The default logger does not read `LOG_CALLER`, `LOG_CALLER_SKIP`, or `LOG_TIMESTAMP_FORMAT`. To apply them to the package-level functions, call `log.SetDefault(log.FromEnv())`.

### Advanced Features

#### Log Rotation

Rotate logs based on size, age, and backup count. Rotation needs a regular file: the default writer is stderr, which is never rotated. Open the file, pass it with `WithWriter`, and close the logger on shutdown:

```go
f, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
if err != nil {
    return err
}

logger := log.New(
    log.WithWriter(f),
    log.WithRotation(
        100,  // MaxSize: 100 MB
        7,    // MaxBackups: keep 7 old files
        30,   // MaxAge: 30 days
        true, // Compress: gzip old files
    ),
)
defer logger.Close()
```

- Rotated files are named `<file>.<timestamp>`, or `<file>.<timestamp>.gz` when compressed, for example `app.log.2024-10-03T10-15-30.000000000.gz`.
- The logger takes over the file. On rotation it closes the file, renames it, and reopens it by path, so do not write to your own handle afterwards.
- `Close` waits for background compression and closes the file.
- If a rotation step fails, the logger reports it on stderr and keeps logging.
- Any other writer, such as stderr, a pipe, or several writers passed to `WithWriters`, is used as is without rotation.

#### Sampling

Reduce log volume by sampling (useful for high-frequency logs):

```go
logger := log.New(
    log.WithSampling(
        100,  // Log first 100 messages
        100,  // Then log every 100th message
    ),
)
```

Sampling counts records below ERROR. Records at ERROR and above are always written and are not counted. Hooks see every record, including those sampling drops.

#### Buffered Writing

Buffer logs for better performance with periodic flushing:

```go
logger := log.New(
    log.WithBuffer(
        8192,                    // 8KB buffer
        100*time.Millisecond,    // Flush every 100ms
    ),
)
defer logger.Close() // Flushes buffered output
```

Output is flushed on the interval, by `logger.Flush()`, and at once after every record at ERROR or above, including FATAL. Call `Close` before the program exits, or buffered records can be lost.

For a handler from `NewHandler`, the returned `slog.Handler` implements `io.Closer` and has a `Flush() error` method:

```go
handler := log.NewHandler(log.WithBuffer(8192, 100*time.Millisecond))
defer handler.(io.Closer).Close()
```

#### Multiple Writers (Fan-out)

Write logs to multiple destinations simultaneously:

```go
logger := log.New(
    log.WithWriters(
        os.Stdout,
        fileWriter,
        networkWriter,
    ),
)
```

#### Hooks

Register hooks to intercept log entries (e.g., send errors to Sentry):

```go
// Global hook (affects all loggers, including those created earlier)
log.RegisterHook(func(entry *log.Entry) error {
    if entry.Level >= log.ERROR {
        sentry.CaptureException(entry.Error)
    }
    return nil
})

// Per-logger hook
logger := log.New(
    log.WithHook(func(entry *log.Entry) error {
        metrics.IncrementCounter("logs", entry.Level.String())
        return nil
    }),
)
```

Global hooks run first, then the logger's own hooks. A hook that returns an error drops the record. `Entry.Fields` holds the logger's own fields (from `WithDefaultFields` and `WithFields`) followed by the fields of the call.

#### Context Integration

Store and retrieve loggers from context:

```go
// Add logger to context
ctx := log.ContextWithLogger(ctx, logger)

// Retrieve and use logger from context
log.FromContext(ctx).Info("message with context logger")

// Falls back to default logger if none in context
log.FromContext(context.Background()).Info("uses default")
```

#### Lazy Evaluation

Avoid expensive operations when log level is disabled:

```go
log.Debug("data dump", log.Lazy(func() any {
    return expensiveSerialize(data)
}))
// Function only called if DEBUG level is enabled
```

`log.Lazy` as an argument prints with an empty key, for example `=value` in the console format. To give the value a name, use its `Value`:

```go
log.Debug("data dump", slog.Any("dump", log.Lazy(func() any {
    return expensiveSerialize(data)
}).Value))
```

In `WithFields` or `WithDefaultFields`, the function runs once, when the logger is created, and the result is reused for every record.

### Testing Support

Built-in testing utilities for unit tests:

```go
func TestMyFunction(t *testing.T) {
    // Create test logger with hook
    logger, hook := log.NewTestLogger()
    
    // Use logger in your code
    myFunction(logger)
    
    // Assert on captured logs
    assert.Equal(t, 3, hook.Count())
    assert.True(t, hook.HasMessage("expected message"))
    assert.True(t, hook.HasLevel(log.ERROR))
    assert.Equal(t, "last message", hook.LastEntry().Message)
    
    // Check specific level counts
    assert.Equal(t, 1, hook.CountLevel(log.ERROR))
    
    // Reset for next test
    hook.Reset()
}
```

### Custom Exit Handler

Customize behavior for FATAL logs:

```go
log.SetExitHandler(func(code int) {
    cleanup()
    os.Exit(code)
})
```

### Slog Compatibility

#### Direct slog.Handler Usage

For slog-first workflows, create a handler directly and use it with `slog.New()`:

```go
handler := log.NewHandler(
    log.WithLevel(log.DEBUG),
    log.WithFormat(log.FormatJSON),
    log.WithDefaultFields("service", "api", "version", "1.0"),
)

logger := slog.New(handler)
logger.Info("using slog with enhanced features")
```

All options work with `NewHandler()`:
- Log levels, formats, and writers
- Rotation, sampling, and buffering
- Hooks and caller information
- Default fields (applied via `handler.WithAttrs()`)

This is useful when:
- You prefer working directly with `slog.Logger`
- You need to pass a handler to third-party libraries
- You want a pure slog workflow with enhanced features

#### Access Underlying Logger

Access the underlying `*slog.Logger` for compatibility:

```go
logger := log.New()
slogLogger := logger.Slog()
// Use with any library that expects *slog.Logger
```

## Performance

Run with `go test -bench 'BenchmarkLoggerInfo$|BenchmarkSlogInfo$|BenchmarkLoggerDisabledLevel$' -benchmem` (AMD Ryzen 5 2600, Go 1.26). The first two write to an in-memory buffer, which dominates their time. `BenchmarkLoggerInfo` uses the console format and `BenchmarkSlogInfo` uses slog's JSON handler.

```
BenchmarkLoggerInfo-12             109353    11613 ns/op    1294 B/op    2 allocs/op
BenchmarkSlogInfo-12               101526    12062 ns/op     338 B/op    0 allocs/op
BenchmarkLoggerDisabledLevel-12  46629140    24.02 ns/op       8 B/op    0 allocs/op
```

The logger takes about as long per call as raw slog here, but it allocates more per call. A disabled level costs about 24 ns.

## Examples

See the [examples](examples/) directory for complete working examples:

- [Basic usage](examples/basic/)
- [Production setup](examples/production/)
- [Direct slog.Handler](examples/slog_handler/)
- [Testing](examples/testing/)
- [Hooks integration](examples/hooks/)
- [Context usage](examples/context/)
- [CLI output](examples/cli/)
- [Dynamic log levels](examples/dynamic_level/)
- [Logging without timestamps](examples/no_timestamp/)

## Best Practices

1. **Use package-level functions for simple cases**: `log.Info()`, `log.Error()`, etc.
2. **Create custom loggers for services**: Configure once with options, use throughout the service
3. **Add context fields**: Use `WithFields()` to add request IDs, user IDs, etc.
4. **Check levels for expensive operations**: Use `IsDebugEnabled()` before expensive computations
5. **Use JSON format in production**: Better for log aggregation and parsing
6. **Enable caller info for debugging**: Use `WithCaller()` option during development
7. **Set up log rotation**: Prevent disk space issues in production
8. **Use hooks for integrations**: Integrate with Sentry, metrics, etc.
9. **Test with TestLogger**: Capture and assert on logs in unit tests
10. **Configure via environment**: Use `FromEnv()` for 12-factor app compliance

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT License - see [LICENSE](LICENSE) file for details.

## Acknowledgments

Built on top of Go's excellent `log/slog` package introduced in Go 1.21.

