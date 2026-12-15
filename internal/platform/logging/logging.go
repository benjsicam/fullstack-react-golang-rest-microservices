// Package logging sets up the structured logs of every service: one JSON object per line on stdout (or a coloured
// line per record for a terminal), with the service's name, the host, the process and the id of the request being
// handled (and its trace and span, when it is traced), and with credentials redacted wherever they appear.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"go.opentelemetry.io/otel/trace"
)

// Levels beyond slog's own, named as the operators know them from LOG_LEVEL.
const (
	LevelTrace = slog.LevelDebug - 4
	LevelFatal = slog.LevelError + 4
)

// Redacted replaces the value of a redacted attribute.
const Redacted = "[Redacted]"

// redactedKeys are the attribute keys (any case, at any depth) whose values never reach the logs: passwords,
// tokens and the credentials of HTTP requests.
var redactedKeys = map[string]bool{
	"password":        true,
	"passwordhash":    true,
	"password_hash":   true,
	"currentpassword": true,
	"newpassword":     true,
	"confirmpassword": true,
	"accesstoken":     true,
	"refreshtoken":    true,
	"token":           true,
	"authorization":   true,
	"cookie":          true,
	"set-cookie":      true,
}

// Config is what the logs look like, from LOG_LEVEL and LOG_FORMAT.
type Config struct {
	// Service is the name of the service, in every line.
	Service string
	// Level is one of fatal, error, warn, info (the default), debug, trace or silent.
	Level string
	// Format is json, or pretty for a terminal. Empty: pretty in development, json otherwise.
	Format string
	// Development is whether the service runs on a developer's machine (APP_ENV=development).
	Development bool
}

// ParseLevel is the slog level of a LOG_LEVEL value, and false for "silent". Unknown values are "info".
func ParseLevel(value string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "fatal":
		return LevelFatal, true
	case "error":
		return slog.LevelError, true
	case "warn":
		return slog.LevelWarn, true
	case "debug":
		return slog.LevelDebug, true
	case "trace":
		return LevelTrace, true
	case "silent":
		return 0, false
	default:
		return slog.LevelInfo, true
	}
}

// IsPretty is whether the logs are for a terminal: LOG_FORMAT=pretty, or no LOG_FORMAT in development.
func (c Config) IsPretty() bool {
	if c.Format != "" {
		return strings.EqualFold(c.Format, "pretty")
	}

	return c.Development
}

// New is the logger of a service, writing to w (stdout in production).
func New(cfg Config, w io.Writer) *slog.Logger {
	level, enabled := ParseLevel(cfg.Level)
	if !enabled {
		return slog.New(slog.DiscardHandler)
	}

	var handler slog.Handler
	if cfg.IsPretty() {
		handler = tint.NewTextHandler(w, &tint.Options{Level: level, ReplaceAttr: redact, TimeFormat: time.TimeOnly})
	} else {
		handler = slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: replaceJSON})
	}

	hostname, _ := os.Hostname()

	return slog.New(&contextHandler{Handler: handler}).With(
		slog.String("service", cfg.Service),
		slog.String("hostname", hostname),
		slog.Int("pid", os.Getpid()),
	)
}

// replaceJSON redacts credentials, and names the levels as words, in lower case, as LOG_LEVEL does.
func replaceJSON(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && attr.Key == slog.LevelKey {
		level, _ := attr.Value.Any().(slog.Level)

		return slog.String(slog.LevelKey, LevelName(level))
	}

	return redact(groups, attr)
}

// LevelName is the name of a level as LOG_LEVEL spells it.
func LevelName(level slog.Level) string {
	switch {
	case level >= LevelFatal:
		return "fatal"
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warn"
	case level >= slog.LevelInfo:
		return "info"
	case level >= slog.LevelDebug:
		return "debug"
	default:
		return "trace"
	}
}

func redact(_ []string, attr slog.Attr) slog.Attr {
	if redactedKeys[strings.ToLower(attr.Key)] {
		return slog.String(attr.Key, Redacted)
	}

	return attr
}

// Keys of the trace context in log records, as OpenTelemetry names them for logs that are not OTLP (Trace Context in
// Non-OTLP Log Formats): a log backend links them to the trace in Jaeger, and the other way round.
const (
	TraceIDKey    = "trace_id"
	SpanIDKey     = "span_id"
	TraceFlagsKey = "trace_flags"
)

// contextHandler adds the id of the request being handled, and the trace and span it belongs to, from the context,
// to every record.
type contextHandler struct {
	slog.Handler
}

func (h *contextHandler) Handle(ctx context.Context, record slog.Record) error {
	if id := RequestID(ctx); id != "" {
		record.AddAttrs(slog.String("requestId", id))
	}

	// trace_flags says whether the trace was sampled, that is whether the backend has it: unsampled ids still tie
	// together the log lines of one request across the services
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		record.AddAttrs(
			slog.String(TraceIDKey, span.TraceID().String()),
			slog.String(SpanIDKey, span.SpanID().String()),
			slog.String(TraceFlagsKey, span.TraceFlags().String()),
		)
	}

	return h.Handler.Handle(ctx, record)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}

// Err is the attribute of an error.
func Err(err error) slog.Attr {
	return slog.Any("err", err)
}
