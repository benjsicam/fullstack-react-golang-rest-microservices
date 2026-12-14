// Package health implements the standard gRPC health checking protocol (grpc.health.v1.Health) for the services, for
// grpc_health_probe, the services' own healthcheck command and Kubernetes' native gRPC probes:
//
//   - "" (the whole server) and the service's own names report readiness: SERVING only when its dependencies (the
//     database) answer.
//   - "liveness" reports that the process is up, without touching the database, so that a database outage takes
//     pods out of rotation instead of restarting them.
package health

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

// Liveness is the name of the service that reports that the process is up.
const Liveness = "liveness"

// CheckTimeout is how long a readiness check may take.
const CheckTimeout = 2 * time.Second

// watchInterval is how often a Watch checks again.
var watchInterval = 5 * time.Second

// Checker is a readiness check: nil when the service can serve.
type Checker func(ctx context.Context) error

// Server is the health service of a gRPC server.
type Server struct {
	healthpb.UnimplementedHealthServer

	services map[string]bool
	check    Checker
}

// NewServer is the health service of a server that serves these gRPC services (such as blog.users.v1.UserService).
func NewServer(check Checker, services ...string) *Server {
	known := map[string]bool{"": true}
	for _, service := range services {
		known[service] = true
	}

	return &Server{services: known, check: check}
}

func (s *Server) status(ctx context.Context, service string) (healthpb.HealthCheckResponse_ServingStatus, error) {
	if service == Liveness {
		return healthpb.HealthCheckResponse_SERVING, nil
	}

	if !s.services[service] {
		return healthpb.HealthCheckResponse_SERVICE_UNKNOWN, status.Error(codes.NotFound, "unknown service")
	}

	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()

	if s.check != nil && s.check(ctx) != nil {
		return healthpb.HealthCheckResponse_NOT_SERVING, nil
	}

	return healthpb.HealthCheckResponse_SERVING, nil
}

// Check reports the status of a service.
func (s *Server) Check(ctx context.Context, request *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	serving, err := s.status(ctx, request.GetService())
	if err != nil {
		return nil, err
	}

	return &healthpb.HealthCheckResponse{Status: serving}, nil
}

// List reports the status of every service.
func (s *Server) List(ctx context.Context, _ *healthpb.HealthListRequest) (*healthpb.HealthListResponse, error) {
	statuses := make(map[string]*healthpb.HealthCheckResponse, len(s.services)+1)

	for service := range s.services {
		serving, _ := s.status(ctx, service)
		statuses[service] = &healthpb.HealthCheckResponse{Status: serving}
	}

	statuses[Liveness] = &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}

	return &healthpb.HealthListResponse{Statuses: statuses}, nil
}

// Watch sends the status of a service, and again each time it changes, until the caller goes away.
func (s *Server) Watch(request *healthpb.HealthCheckRequest, stream healthpb.Health_WatchServer) error {
	ctx := stream.Context()
	last := healthpb.HealthCheckResponse_UNKNOWN
	ticker := time.NewTicker(watchInterval)

	defer ticker.Stop()

	for {
		serving, _ := s.status(ctx, request.GetService())

		if serving != last {
			if err := stream.Send(&healthpb.HealthCheckResponse{Status: serving}); err != nil {
				return err
			}

			last = serving
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Probe checks a server's health service, as grpc_health_probe does: an error unless it reports SERVING.
func Probe(ctx context.Context, address, service string) error {
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	response, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: service})
	if err != nil {
		return err
	}

	if response.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return errors.New("service " + response.GetStatus().String())
	}

	return nil
}
