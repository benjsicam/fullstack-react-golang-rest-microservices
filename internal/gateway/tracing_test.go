package gateway

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/logging"
)

var (
	recorderOnce sync.Once
	spanRecorder *tracetest.SpanRecorder
)

// recordSpans installs a tracer provider that keeps the spans in memory, once for the package's tests: instrumentation
// keeps the global provider it got first.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()

	recorderOnce.Do(func() {
		spanRecorder = tracetest.NewSpanRecorder()
		otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder)))
		otel.SetTextMapPropagator(propagation.TraceContext{})
	})

	return spanRecorder
}

// serverSpan is the span of the request with this request id.
func serverSpan(t *testing.T, recorder *tracetest.SpanRecorder, requestID string) sdktrace.ReadOnlySpan {
	t.Helper()

	for _, span := range recorder.Ended() {
		for _, attr := range span.Attributes() {
			if attr.Key == logging.RequestIDAttribute && attr.Value.AsString() == requestID {
				return span
			}
		}
	}

	require.Failf(t, "no span", "no span for request %s", requestID)

	return nil
}

const incomingTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestRequestSpans(t *testing.T) {
	recorder := recordSpans(t)
	g, _ := newTestGateway(t)

	request := httptest.NewRequest(http.MethodGet, "/users?first=0", nil)
	request.Header.Set(logging.RequestIDKey, "req-span-1")
	g.ServeHTTP(httptest.NewRecorder(), request)

	span := serverSpan(t, recorder, "req-span-1")
	assert.Equal(t, "GET /users", span.Name())
	assert.Equal(t, trace.SpanKindServer, span.SpanKind())

	attrs := map[string]any{}
	for _, attr := range span.Attributes() {
		attrs[string(attr.Key)] = attr.Value.AsInterface()
	}

	assert.Equal(t, "/users", attrs["http.route"])
	assert.EqualValues(t, http.StatusUnauthorized, attrs["http.response.status_code"])

	// Probes are not traced
	before := len(recorder.Ended())
	g.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assert.Len(t, recorder.Ended(), before)
}

func TestUntrustedTraceContextStartsANewTrace(t *testing.T) {
	recorder := recordSpans(t)
	g, _ := newTestGateway(t)

	request := httptest.NewRequest(http.MethodGet, "/users", nil)
	request.Header.Set(logging.RequestIDKey, "req-span-untrusted")
	request.Header.Set("Traceparent", incomingTraceparent)
	g.ServeHTTP(httptest.NewRecorder(), request)

	span := serverSpan(t, recorder, "req-span-untrusted")
	assert.False(t, span.Parent().IsValid())
	assert.NotEqual(t, "4bf92f3577b34da6a3ce929d0e0e4736", span.SpanContext().TraceID().String())
	require.Len(t, span.Links(), 1)
	assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", span.Links()[0].SpanContext.TraceID().String())
}

func TestTrustedProxyTraceContextIsContinued(t *testing.T) {
	recorder := recordSpans(t)
	g, _ := newTestGateway(t, func(config *Config) { config.TrustProxy = "192.0.2.0/24" })

	request := httptest.NewRequest(http.MethodGet, "/users", nil)
	request.RemoteAddr = "192.0.2.10:4242"
	request.Header.Set(logging.RequestIDKey, "req-span-trusted")
	request.Header.Set("Traceparent", incomingTraceparent)
	g.ServeHTTP(httptest.NewRecorder(), request)

	span := serverSpan(t, recorder, "req-span-trusted")
	assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", span.SpanContext().TraceID().String())
	assert.Equal(t, "00f067aa0ba902b7", span.Parent().SpanID().String())
}
