// Package mailer is the mailer microservice: it renders the blog's account emails and sends them over SMTP.
package mailer

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/wneessen/go-mail"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"

	mailerv1 "github.com/benjsicam/react-golang-rest-microservices/gen/blog/mailer/v1"
	"github.com/benjsicam/react-golang-rest-microservices/internal/platform/rpcerr"
)

// Name is the service's name.
const Name = "mailer-svc"

// tracer makes the spans of rendering and sending, within the span of the SendMail call. They never carry the
// address or the data: those are personal, and the data can hold a password reset link.
var tracer = otel.Tracer("github.com/benjsicam/react-golang-rest-microservices/internal/mailer")

// templateAttribute is the span attribute of the template of a mail.
const templateAttribute = attribute.Key("app.mail.template")

// DefaultFrom is the sender of every mail, unless MAIL_FROM says otherwise.
const DefaultFrom = `"REST Blog" <no-reply@localhost>`

// The messages of the errors of SendMail.
const (
	MsgUnknownTemplate  = "Unknown template."
	MsgInvalidRecipient = "The recipient must be one email address."
)

// SMTPConfig is the SMTP server, from SMTP_* and MAIL_FROM.
type SMTPConfig struct {
	Host string `env:"SMTP_HOST" envDefault:"localhost"`
	// Port is 587 (STARTTLS), or 465 when Secure, unless set.
	Port int `env:"SMTP_PORT"`
	// Secure is TLS from the start (port 465). Otherwise STARTTLS, when the server offers it (port 587).
	Secure bool `env:"SMTP_SECURE"`
	// User and Password: none for a server that needs no login, such as a local relay or Mailpit.
	User     string `env:"SMTP_USER"`
	Password string `env:"SMTP_PASS"`
	From     string `env:"MAIL_FROM"`
}

// Sender sends a rendered mail to one address.
type Sender interface {
	Send(ctx context.Context, to string, mail Rendered) error
}

// SMTPSender sends mails over SMTP.
type SMTPSender struct {
	config SMTPConfig
	from   string
}

// NewSMTPSender checks the SMTP configuration: a port that is not one stops the service at startup, rather than send
// to another port than the one configured.
func NewSMTPSender(config SMTPConfig) (*SMTPSender, error) {
	if config.Port == 0 {
		config.Port = 587
		if config.Secure {
			config.Port = 465
		}
	}

	if config.Port < 1 || config.Port > 65535 {
		return nil, fmt.Errorf("SMTP_PORT must be a port number, not %d", config.Port)
	}

	from := config.From
	if from == "" {
		from = DefaultFrom
	}

	if err := mail.NewMsg().From(from); err != nil {
		return nil, fmt.Errorf("MAIL_FROM is not an address: %w", err)
	}

	return &SMTPSender{config: config, from: from}, nil
}

func (s *SMTPSender) client() (*mail.Client, error) {
	options := []mail.Option{mail.WithPort(s.config.Port), mail.WithTimeout(10 * time.Second)}

	if s.config.Secure {
		options = append(options, mail.WithSSL())
	} else {
		options = append(options, mail.WithTLSPolicy(mail.TLSOpportunistic))
	}

	if s.config.User != "" {
		options = append(options, mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover), mail.WithUsername(s.config.User), mail.WithPassword(s.config.Password))
	}

	return mail.NewClient(s.config.Host, options...)
}

// Send sends a mail.
func (s *SMTPSender) Send(ctx context.Context, to string, rendered Rendered) error {
	message := mail.NewMsg()

	if err := message.From(s.from); err != nil {
		return err
	}

	if err := message.To(to); err != nil {
		return err
	}

	message.Subject(rendered.Subject)
	message.SetBodyString(mail.TypeTextPlain, rendered.Text)
	message.AddAlternativeString(mail.TypeTextHTML, rendered.HTML)

	ctx, span := tracer.Start(ctx, "smtp send", trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(
		semconv.ServerAddress(s.config.Host),
		semconv.ServerPort(s.config.Port),
		semconv.NetworkProtocolName("smtp"),
	))
	defer span.End()

	client, err := s.client()
	if err == nil {
		err = client.DialAndSendWithContext(ctx, message)
	}

	if err != nil {
		err = redactAddresses(err, to)
		span.RecordError(err)
		span.SetStatus(codes.Error, "mail not sent")
	}

	return err
}

// emailAddress matches what looks like an email address in a message: a local part (quoted, or with any character
// an address may have unquoted, apostrophes included), then a domain.
var emailAddress = regexp.MustCompile(`(?:"[^"\r\n]*"|[^\s<>"@,;:()\[\]]+)@[^\s<>"'@,;:()\[\]]+`)

// addressRedactedError is an error with the email addresses in its message replaced: SMTP servers quote the
// recipient in their replies ("550 5.1.1 <jane@example.com>: Recipient address rejected"), and the message reaches
// the logs and the traces. It unwraps to the original, so that a network error is still told apart.
type addressRedactedError struct {
	err error
	to  string
}

func (e addressRedactedError) Error() string {
	message := e.err.Error()
	// The recipient itself, however it is written, then anything else that looks like an address
	if e.to != "" {
		message = strings.ReplaceAll(message, e.to, "[address]")
	}

	return emailAddress.ReplaceAllString(message, "[address]")
}

func (e addressRedactedError) Unwrap() error { return e.err }

// redactAddresses is err, with neither the recipient nor any other email address in its message.
func redactAddresses(err error, to string) error { return addressRedactedError{err: err, to: to} }

// Server is the MailerService.
type Server struct {
	mailerv1.UnimplementedMailerServiceServer

	renderer *Renderer
	sender   Sender
	logger   *slog.Logger
}

// NewServer is the MailerService, sending with sender.
func NewServer(renderer *Renderer, sender Sender, logger *slog.Logger) *Server {
	return &Server{renderer: renderer, sender: sender, logger: logger}
}

// SendMail renders a template with its data and sends it to one address. Neither the address nor the data is logged:
// they are personal, and the data can hold a password reset link.
func (s *Server) SendMail(ctx context.Context, request *mailerv1.SendMailRequest) (*mailerv1.SendMailResponse, error) {
	definition, ok := Templates[request.GetTemplate()]
	if !ok {
		return nil, rpcerr.InvalidArgument(MsgUnknownTemplate)
	}

	if !IsSingleAddress(request.GetTo()) {
		return nil, rpcerr.InvalidArgument(MsgInvalidRecipient)
	}

	context, invalid := Context(definition, request.GetData().AsMap())
	if invalid != "" {
		return nil, rpcerr.InvalidArgument(fmt.Sprintf("The %s field is missing or invalid.", invalid))
	}

	trace.SpanFromContext(ctx).SetAttributes(templateAttribute.String(request.GetTemplate()))

	_, span := tracer.Start(ctx, "render "+request.GetTemplate())
	rendered, err := s.renderer.Render(request.GetTemplate(), context)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "template not rendered")
	}

	span.End()

	if err != nil {
		return nil, err
	}

	if err := s.sender.Send(ctx, request.GetTo(), rendered); err != nil {
		return nil, fmt.Errorf("sending %s: %w", request.GetTemplate(), err)
	}

	s.logger.InfoContext(ctx, "Mail sent", slog.String("template", request.GetTemplate()))

	return &mailerv1.SendMailResponse{}, nil
}
