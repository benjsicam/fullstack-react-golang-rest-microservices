package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/logging"
)

func TestNewWritesJSONWithServiceLevelAndRequestID(t *testing.T) {
	var out bytes.Buffer

	logger := logging.New(logging.Config{Service: "users-svc", Level: "debug", Format: "json"}, &out)
	ctx := logging.WithRequestID(context.Background(), "req-1")

	logger.DebugContext(ctx, "hello", slog.String("password", "secret"), slog.Group("body", slog.String("refreshToken", "t")))

	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.Equal(t, "debug", line["level"])
	assert.Equal(t, "users-svc", line["service"])
	assert.Equal(t, "req-1", line["requestId"])
	assert.Equal(t, logging.Redacted, line["password"])
	assert.Equal(t, logging.Redacted, line["body"].(map[string]any)["refreshToken"])
}

func TestLevels(t *testing.T) {
	for value, want := range map[string]string{"fatal": "fatal", "ERROR": "error", "warn": "warn", "": "info", "nope": "info", "debug": "debug", "trace": "trace"} {
		level, enabled := logging.ParseLevel(value)
		assert.True(t, enabled)
		assert.Equal(t, want, logging.LevelName(level), value)
	}

	_, enabled := logging.ParseLevel("silent")
	assert.False(t, enabled)

	var out bytes.Buffer
	logging.New(logging.Config{Level: "silent"}, &out).Error("nothing")
	assert.Empty(t, out.String())

	logging.New(logging.Config{Level: "warn", Format: "json"}, &out).Info("filtered")
	assert.Empty(t, out.String())
}

func TestPretty(t *testing.T) {
	assert.True(t, logging.Config{Development: true}.IsPretty())
	assert.False(t, logging.Config{}.IsPretty())
	assert.False(t, logging.Config{Development: true, Format: "json"}.IsPretty())
	assert.True(t, logging.Config{Format: "pretty"}.IsPretty())

	var out bytes.Buffer
	logging.New(logging.Config{Format: "pretty"}, &out).Info("hi", slog.String("token", "x"))
	assert.Contains(t, out.String(), "hi")
	assert.NotContains(t, out.String(), "=x")
}

func TestRequestID(t *testing.T) {
	assert.Equal(t, "abc.DEF:1-2_3", logging.NewRequestID("abc.DEF:1-2_3"))
	assert.Len(t, logging.NewRequestID(""), 36)
	assert.Len(t, logging.NewRequestID("has space"), 36)
	assert.Len(t, logging.NewRequestID(strings.Repeat("a", 129)), 36)
	assert.Empty(t, logging.RequestID(context.Background()))
}

func TestTraceContextInRecords(t *testing.T) {
	var out bytes.Buffer

	logger := logging.New(logging.Config{Service: "posts-svc", Format: "json"}, &out)

	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled,
	}))

	logger.InfoContext(ctx, "traced")

	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", line[logging.TraceIDKey])
	assert.Equal(t, "00f067aa0ba902b7", line[logging.SpanIDKey])
	assert.Equal(t, "01", line[logging.TraceFlagsKey])

	out.Reset()
	logger.InfoContext(context.Background(), "untraced")
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.NotContains(t, out.String(), logging.TraceIDKey)
}
