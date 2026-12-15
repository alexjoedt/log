package log

import (
	"os"
	"strconv"
	"strings"
)

// getDefaultLevel returns the default log level from environment or INFO.
func getDefaultLevel() Level {
	if l, ok := parseLevel(os.Getenv("LOG_LEVEL")); ok {
		return l
	}
	return INFO
}

// getDefaultFormat returns the default format from environment or console.
func getDefaultFormat() Format {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("LOG_FORMAT"))) {
	case "json":
		return FormatJSON
	case "text":
		return FormatText
	case "cli":
		return FormatCLI
	}
	return FormatConsole
}

// getEnvBool returns a boolean from an environment variable.
func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if b, err := strconv.ParseBool(value); err == nil {
			return b
		}
	}
	return defaultValue
}

// getEnvInt returns an integer from an environment variable.
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return defaultValue
}

// FromEnv creates a logger with configuration from environment variables.
// Supported environment variables:
//   - LOG_LEVEL: any spelling accepted by ParseLogLevel, such as trace, debug,
//     info, warn, error, fatal (default: info)
//   - LOG_FORMAT: json, text, console, cli (default: console)
//   - LOG_CALLER: true/false - enable caller info (default: false)
//   - LOG_CALLER_SKIP: number - adjust caller depth (default: 2)
//   - LOG_TIMESTAMP_FORMAT: Go time layout for the console format's timestamps,
//     such as 2006-01-02T15:04:05Z07:00 (default: RFC3339). The JSON and text
//     formats use slog's own time format.
func FromEnv() *Logger {
	var opts []Option

	// Level is already set via getDefaultLevel() in New()
	// Format is already set via getDefaultFormat() in New()

	if getEnvBool("LOG_CALLER", false) {
		opts = append(opts, WithCaller())
	}

	callerSkip := getEnvInt("LOG_CALLER_SKIP", 2)
	if callerSkip != 2 {
		opts = append(opts, WithCallerSkip(callerSkip))
	}

	if timestampFormat := os.Getenv("LOG_TIMESTAMP_FORMAT"); timestampFormat != "" {
		opts = append(opts, WithTimestampFormat(timestampFormat))
	}

	return New(opts...)
}

// WithCLISymbols enables a symbol prefix on every line of CLI format output;
// without it, lines are the message only. The symbol follows the level: ✓ for
// Success, ✗ for Failure, ERROR and FATAL, ⚠ for WARN, • for INFO and Step, and
// → for DEBUG and TRACE. NewCLILogger enables it. This option only affects
// FormatCLI.
func WithCLISymbols() Option {
	return func(c *Config) {
		c.CLISymbols = true
	}
}

// WithCLIFields controls whether structured key=value fields are appended to
// log lines when using FormatCLI. It defaults to false for loggers created with
// New or NewHandler, so WithFormat(FormatCLI) alone prints the message only.
// NewCLILogger sets it to true; pass false to suppress fields there. Success,
// Failure and Step never print fields.
func WithCLIFields(enabled bool) Option {
	return func(c *Config) {
		c.CLIFields = enabled
	}
}
