// Package mail sends plain-text email over SMTP. When no SMTP URL is
// configured the sender is disabled: Send returns ErrDisabled and logs only
// "mail disabled". Credentials, tokens and links are never logged.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrDisabled means mail is not configured (SMTP_URL unset).
var ErrDisabled = errors.New("mail disabled")

// Sender sends one plain-text email.
type Sender interface {
	Send(ctx context.Context, to, subject, text string) error
}

type disabledSender struct{}

func (disabledSender) Send(context.Context, string, string, string) error {
	slog.Info("mail disabled")
	return ErrDisabled
}

// NewSender builds a Sender from an SMTP URL of the form
// smtp://user:pass@host:port (STARTTLS when offered) or smtps://...
// (implicit TLS). An empty URL returns the disabled sender.
func NewSender(rawURL, from string) (Sender, error) {
	if strings.TrimSpace(rawURL) == "" {
		return disabledSender{}, nil
	}
	cfg, err := parseSMTPURL(rawURL, from)
	if err != nil {
		return nil, err
	}
	return &smtpSender{cfg: cfg}, nil
}

type smtpConfig struct {
	host        string
	port        int
	username    string
	password    string
	from        string
	implicitTLS bool
}

func parseSMTPURL(rawURL, from string) (smtpConfig, error) {
	if from == "" {
		from = "seats@localhost"
	}
	if strings.ContainsAny(from, " \t\r\n") {
		return smtpConfig{}, fmt.Errorf("invalid MAIL_FROM")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return smtpConfig{}, fmt.Errorf("invalid SMTP_URL")
	}
	cfg := smtpConfig{from: from}
	switch u.Scheme {
	case "smtp":
		cfg.port = 587
	case "smtps":
		cfg.port = 465
		cfg.implicitTLS = true
	default:
		return smtpConfig{}, fmt.Errorf("SMTP_URL scheme must be smtp or smtps")
	}
	cfg.host = u.Hostname()
	if cfg.host == "" {
		return smtpConfig{}, fmt.Errorf("SMTP_URL host is required")
	}
	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return smtpConfig{}, fmt.Errorf("SMTP_URL port is invalid")
		}
		cfg.port = port
	}
	if u.User != nil {
		cfg.username = u.User.Username()
		cfg.password, _ = u.User.Password()
		if cfg.username == "" {
			return smtpConfig{}, fmt.Errorf("SMTP_URL username is empty")
		}
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return smtpConfig{}, fmt.Errorf("SMTP_URL must not have a path, query or fragment")
	}
	return cfg, nil
}

type smtpSender struct{ cfg smtpConfig }

func (s *smtpSender) Send(ctx context.Context, to, subject, text string) error {
	if strings.ContainsAny(to, " \t\r\n") || strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("invalid recipient or subject")
	}
	addr := net.JoinHostPort(s.cfg.host, strconv.Itoa(s.cfg.port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: s.cfg.host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	var err error
	if s.cfg.implicitTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	client, err := smtp.NewClient(conn, s.cfg.host)
	if err != nil {
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer func() { _ = client.Close() }()
	if !s.cfg.implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}
	if s.cfg.username != "" {
		auth := smtp.PlainAuth("", s.cfg.username, s.cfg.password, s.cfg.host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(s.cfg.from); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	msg := "From: " + s.cfg.from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		strings.ReplaceAll(text, "\n", "\r\n")
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp send: %w", err)
	}
	return client.Quit()
}
