package grpcserver_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	mailerv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/mailer/v1"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/grpcclient"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/grpcserver"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/logging"
)

// failingMailer fails every call with an error that is not the caller's.
type failingMailer struct {
	mailerv1.UnimplementedMailerServiceServer
}

var errSMTPDown = errors.New("dial tcp 10.0.0.1:587: connection refused")

func (failingMailer) SendMail(context.Context, *mailerv1.SendMailRequest) (*mailerv1.SendMailResponse, error) {
	return nil, errSMTPDown
}

// A call from the gateway joins its trace: the client span and the server span share the trace, the server span is
// the client span's child, and carries the request id and the cause of the failure, which the caller only sees as
// INTERNAL. Health checks are not traced.
func TestTracePropagation(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	otel.SetTextMapPropagator(propagation.TraceContext{})

	server := grpcserver.New(grpcserver.Options{
		Logger:   slog.New(slog.DiscardHandler),
		Services: []string{mailerv1.MailerService_ServiceDesc.ServiceName},
	}, func(server *grpc.Server) { mailerv1.RegisterMailerServiceServer(server, failingMailer{}) })

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpcclient.Dial(listener.Addr().String(), 5*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	ctx, parent := otel.Tracer("test").Start(logging.WithRequestID(context.Background(), "req-grpc-1"), "GET /posts")

	_, err = mailerv1.NewMailerServiceClient(conn).SendMail(ctx, &mailerv1.SendMailRequest{Template: "x", To: "a@b.c"})
	require.Error(t, err)

	_, err = healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	require.NoError(t, err)

	parent.End()

	var client, srv sdktrace.ReadOnlySpan

	for _, span := range recorder.Ended() {
		assert.NotContains(t, span.Name(), "grpc.health")

		switch span.SpanKind() {
		case trace.SpanKindClient:
			client = span
		case trace.SpanKindServer:
			srv = span
		default:
		}
	}

	require.NotNil(t, client)
	require.NotNil(t, srv)

	assert.Equal(t, "blog.mailer.v1.MailerService/SendMail", srv.Name())
	assert.Equal(t, parent.SpanContext().TraceID(), client.SpanContext().TraceID())
	assert.Equal(t, parent.SpanContext().TraceID(), srv.SpanContext().TraceID())
	assert.Equal(t, client.SpanContext().SpanID(), srv.Parent().SpanID())
	assert.Equal(t, codes.Error, srv.Status().Code)

	var requestID string

	for _, attr := range srv.Attributes() {
		if attr.Key == logging.RequestIDAttribute {
			requestID = attr.Value.AsString()
		}
	}

	assert.Equal(t, "req-grpc-1", requestID)

	var recorded bool

	for _, event := range srv.Events() {
		for _, attr := range event.Attributes {
			if attr.Key == "exception.message" && attr.Value.AsString() == errSMTPDown.Error() {
				recorded = true
			}
		}
	}

	assert.True(t, recorded, "the server span records the cause of the failure")
}

// panickingMailer panics in every call.
type panickingMailer struct {
	mailerv1.UnimplementedMailerServiceServer
}

func (panickingMailer) SendMail(context.Context, *mailerv1.SendMailRequest) (*mailerv1.SendMailResponse, error) {
	panic("boom")
}

// A panic reaches the caller as INTERNAL, and the call's span records the panic itself.
func TestPanicRecordedOnSpan(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))

	server := grpcserver.New(grpcserver.Options{Logger: slog.New(slog.DiscardHandler)}, func(server *grpc.Server) {
		mailerv1.RegisterMailerServiceServer(server, panickingMailer{})
	})

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	conn, err := grpcclient.Dial(listener.Addr().String(), 5*time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	_, err = mailerv1.NewMailerServiceClient(conn).SendMail(context.Background(), &mailerv1.SendMailRequest{})
	require.Equal(t, grpccodes.Internal, status.Code(err))

	var recorded bool

	for _, span := range recorder.Ended() {
		for _, event := range span.Events() {
			for _, attr := range event.Attributes {
				if attr.Key == "exception.message" && attr.Value.AsString() == "panic: boom" {
					recorded = true
				}
			}
		}
	}

	assert.True(t, recorded, "the server span records the panic")
}
