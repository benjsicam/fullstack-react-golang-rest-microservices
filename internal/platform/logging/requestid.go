package logging

import (
	"context"
	"regexp"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// RequestIDKey is the HTTP header and the gRPC metadata key that carry the id of a request between services.
const RequestIDKey = "x-request-id"

// validRequestID is an id that can go into every log line of a request: printable, without spaces, and short, since
// it comes from another process, and in the end from a client.
var validRequestID = regexp.MustCompile(`^[\w.:-]{1,128}$`)

type requestIDKey struct{}

// NewRequestID is the id of a request that came with value: value itself if it is usable, or a new one.
func NewRequestID(value string) string {
	if validRequestID.MatchString(value) {
		return value
	}

	return uuid.NewString()
}

// RequestIDAttribute is the span attribute of the request id, to find a request's trace in the tracing backend from
// the id a client quotes (every response carries it).
const RequestIDAttribute = attribute.Key("app.request.id")

// WithRequestID is a context of the request with this id: its log lines carry it, and so do the calls it makes and
// the span of the request, if it is traced.
func WithRequestID(ctx context.Context, id string) context.Context {
	trace.SpanFromContext(ctx).SetAttributes(RequestIDAttribute.String(id))

	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID is the id of the request being handled, if any.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)

	return id
}
