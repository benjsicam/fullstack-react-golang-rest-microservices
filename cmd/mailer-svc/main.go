// The mailer microservice: renders the blog's account emails and sends them over SMTP.
package main

import (
	"context"

	"google.golang.org/grpc"

	mailerv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/mailer/v1"
	"github.com/benjsicam/react-golang-rest-microservices/internal/mailer"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/app"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/grpcserver"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/service"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/telemetry"
)

type config struct {
	service.Config

	SMTP mailer.SMTPConfig
}

func main() {
	service.Main(func() {
		config := service.Load[config]()
		logger := config.Logger(mailer.Name)

		app.Run(logger, func(ctx context.Context) error {
			shutdown, err := telemetry.Setup(ctx, telemetry.Options{
				Service: mailer.Name, Version: service.Version, Environment: string(config.Environment), Logger: logger,
			})
			if err != nil {
				return err
			}

			defer func() { _ = shutdown(context.WithoutCancel(ctx)) }()

			renderer, err := mailer.NewRenderer()
			if err != nil {
				return err
			}

			sender, err := mailer.NewSMTPSender(config.SMTP)
			if err != nil {
				return err
			}

			server := grpcserver.New(grpcserver.Options{
				Logger:     logger,
				Services:   []string{mailerv1.MailerService_ServiceDesc.ServiceName},
				Reflection: !config.Environment.IsProduction(),
			}, func(server *grpc.Server) {
				mailerv1.RegisterMailerServiceServer(server, mailer.NewServer(renderer, sender, logger))
			})

			return grpcserver.Serve(ctx, server, config.GRPC.Address(), logger)
		})
	})
}
