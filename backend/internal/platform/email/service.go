package email

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	To            []string
	Subject, Text string
}
type Sender interface {
	Send(context.Context, Message) error
}

type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }
func IsPermanent(err error) bool       { var target permanentError; return errors.As(err, &target) }
func permanent(err error) error        { return permanentError{err} }

type LogSender struct{ From, FromName, ReplyTo string }

func (s LogSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "development email captured", "from", s.From, "from_name", s.FromName, "reply_to", s.ReplyTo, "to", m.To, "subject", m.Subject)
	return nil
}

type SMTPSender struct {
	Host, Username, Password, From, FromName, ReplyTo, Security string
	Port                                                        int
	Timeout                                                     time.Duration
	// TLSConfig optionally supplies a trusted CA pool; certificate verification stays enabled.
	TLSConfig *tls.Config
}

func (s SMTPSender) Send(ctx context.Context, m Message) error {
	if len(m.To) == 0 {
		return permanent(fmt.Errorf("email has no recipients"))
	}
	if s.Host == "" || s.From == "" || s.Port < 1 || s.Port > 65535 || (s.Security != "tls" && s.Security != "starttls" && s.Security != "none") {
		return permanent(errors.New("invalid SMTP configuration"))
	}
	addresses := append([]string{s.From}, m.To...)
	if s.ReplyTo != "" {
		addresses = append(addresses, s.ReplyTo)
	}
	for _, address := range addresses {
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address != address || strings.ContainsAny(address, "\r\n") {
			return permanent(errors.New("invalid email address"))
		}
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.TLSConfig != nil {
		tlsConfig = s.TLSConfig.Clone()
		tlsConfig.ServerName = s.Host
		tlsConfig.MinVersion = tls.VersionTLS12
		tlsConfig.InsecureSkipVerify = false
	}
	from := mail.Address{Name: s.FromName, Address: s.From}
	headers := []string{"From: " + from.String(), "To: " + strings.Join(m.To, ", "), "Subject: " + mime.QEncoding.Encode("utf-8", header(m.Subject)), "MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: 8bit"}
	if s.ReplyTo != "" {
		headers = append(headers, "Reply-To: "+header(s.ReplyTo))
	}
	body := strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n")
	address := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if s.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return classify("connect to SMTP server", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		if err = conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("set SMTP deadline: %w", err)
		}
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("start SMTP client: %w", err)
	}
	defer client.Close()
	if s.Security == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return permanent(fmt.Errorf("SMTP server does not support STARTTLS"))
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return classify("start SMTP TLS", err)
		}
	}
	if s.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return classify("authenticate with SMTP server", err)
		}
	}
	if err = client.Mail(s.From); err != nil {
		return classify("set SMTP sender", err)
	}
	for _, recipient := range m.To {
		if err = client.Rcpt(recipient); err != nil {
			return classify("set SMTP recipient", err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return classify("start SMTP message", err)
	}
	if _, err = writer.Write([]byte(body)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err = writer.Close(); err != nil {
		return classify("finish SMTP message", err)
	}
	// DATA accepted: a failed QUIT must not trigger duplicate delivery.
	_ = client.Quit()
	return nil
}

func header(value string) string { return strings.NewReplacer("\r", "", "\n", "").Replace(value) }

func classify(action string, err error) error {
	wrapped := fmt.Errorf("%s: %w", action, err)
	var verification *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var invalidCertificate x509.CertificateInvalidError
	var hostname x509.HostnameError
	if errors.As(err, &verification) || errors.As(err, &unknownAuthority) || errors.As(err, &invalidCertificate) || errors.As(err, &hostname) {
		return permanent(wrapped)
	}
	var smtpErr *textproto.Error
	if errors.As(err, &smtpErr) && smtpErr.Code >= 500 {
		return permanent(wrapped)
	}
	return wrapped
}
