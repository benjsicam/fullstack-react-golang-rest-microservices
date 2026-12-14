package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/logging"
)

// readinessTimeout is how long the readiness probe waits for each microservice.
const readinessTimeout = 3 * time.Second

// statusUnreachable is the status of a microservice that did not answer its health check.
const statusUnreachable = "UNREACHABLE"

// Liveness is the answer of the liveness probe.
type Liveness struct {
	Status string `json:"status" enum:"ok"`
}

// Readiness is the answer of the readiness probe.
type Readiness struct {
	Status   string            `json:"status" enum:"ok,error"`
	Services map[string]string `json:"services" doc:"The status of each microservice: UNKNOWN, SERVING, NOT_SERVING, SERVICE_UNKNOWN or UNREACHABLE"`
}

type livenessOutput struct {
	Body Liveness
}

type readinessOutput struct {
	Status int
	Body   Readiness
}

// registerHealth adds the HTTP probes for docker compose and Kubernetes: /healthz (liveness: the gateway is up and
// serving HTTP) and /readyz (readiness: every microservice answers grpc.health.v1 Check with SERVING).
func (g *Gateway) registerHealth() {
	register(g, huma.Operation{
		OperationID: "healthz", Method: http.MethodGet, Path: "/healthz", Tags: []string{"health"},
		Summary: "Liveness", Description: "The gateway is up.",
	}, nil, func(context.Context, *struct{}) (*livenessOutput, error) {
		return &livenessOutput{Body: Liveness{Status: "ok"}}, nil
	})

	register(g, huma.Operation{
		OperationID: "readyz", Method: http.MethodGet, Path: "/readyz", Tags: []string{"health"},
		Summary: "Readiness", Description: "Every microservice reports SERVING.",
		Responses: map[string]*huma.Response{
			"503": {
				Description: "A microservice is not serving",
				Content:     map[string]*huma.MediaType{"application/json": {Schema: &huma.Schema{Ref: "#/components/schemas/Readiness"}}},
			},
		},
	}, nil, g.readyz)
}

func (g *Gateway) readyz(ctx context.Context, _ *struct{}) (*readinessOutput, error) {
	services := make(map[string]string, len(g.clients.Health))

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	for name, client := range g.clients.Health {
		wg.Go(func() {
			checkCtx, cancel := context.WithTimeout(ctx, readinessTimeout)
			defer cancel()

			status := statusUnreachable

			response, err := client.Check(checkCtx, &healthpb.HealthCheckRequest{})
			if err != nil {
				g.logger.WarnContext(ctx, "Health check failed", slog.String("backend", name), logging.Err(err))
			} else {
				status = response.GetStatus().String()
			}

			mu.Lock()
			services[name] = status
			mu.Unlock()
		})
	}

	wg.Wait()

	for _, status := range services {
		if status != healthpb.HealthCheckResponse_SERVING.String() {
			// Probes do not log their requests, so a gateway that is not ready says why here
			g.logger.WarnContext(ctx, "Not ready", slog.Any("services", services))

			return &readinessOutput{Status: http.StatusServiceUnavailable, Body: Readiness{Status: "error", Services: services}}, nil
		}
	}

	return &readinessOutput{Status: http.StatusOK, Body: Readiness{Status: "ok", Services: services}}, nil
}
