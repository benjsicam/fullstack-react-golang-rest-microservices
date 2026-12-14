package gateway

import (
	"context"
	"log/slog"
	"sync"

	"google.golang.org/protobuf/types/known/structpb"

	mailerv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/mailer/v1"
	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/logging"
)

// Mailer sends mails through the mailer service without holding up or failing what the user did: a mail that cannot
// be sent (the mailer or the SMTP server is down, slow or refuses it) is logged, and the user's action stands.
type Mailer struct {
	client mailerv1.MailerServiceClient
	logger *slog.Logger
	wg     sync.WaitGroup
}

// Send starts sending a mail and returns at once. Neither the address nor the data is logged: they are personal, and
// a password reset link in the data would let anyone reading the logs take over the account. The call carries the
// request's id, but not its cancellation: the mail goes out after the response.
func (m *Mailer) Send(ctx context.Context, template, to string, data map[string]any) {
	ctx = context.WithoutCancel(ctx)

	m.wg.Go(func() {
		m.send(ctx, template, to, data)
	})
}

func (m *Mailer) send(ctx context.Context, template, to string, data map[string]any) {
	fields, err := structpb.NewStruct(data)
	if err == nil {
		_, err = m.client.SendMail(ctx, &mailerv1.SendMailRequest{Template: template, To: to, Data: fields})
	}

	if err != nil {
		m.logger.ErrorContext(ctx, "Mail not sent", slog.String("template", template), logging.Err(err))

		return
	}

	m.logger.InfoContext(ctx, "Mail sent", slog.String("template", template))
}

// Wait waits for the mails being sent, at shutdown.
func (m *Mailer) Wait() { m.wg.Wait() }
