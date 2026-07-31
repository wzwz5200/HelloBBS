package mailer

import (
	"fmt"
	"log/slog"
	"net/smtp"

	"bbs/internal/config"
)

type Mailer interface {
	Send(to, subject, htmlBody string) error
}

type SMTPMailer struct {
	host     string
	port     int
	user     string
	password string
	from     string
	log      *slog.Logger
}

func New(cfg *config.Config, log *slog.Logger) Mailer {
	if cfg.SMTPHost == "" {
		return &NoopMailer{log: log}
	}
	return &SMTPMailer{
		host:     cfg.SMTPHost,
		port:     cfg.SMTPPort,
		user:     cfg.SMTPUser,
		password: cfg.SMTPPassword,
		from:     cfg.SMTPFrom,
		log:      log,
	}
}

func (m *SMTPMailer) Send(to, subject, htmlBody string) error {
	addr := fmt.Sprintf("%s:%d", m.host, m.port)
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s",
		m.from, to, subject, htmlBody)
	var auth smtp.Auth
	if m.user != "" {
		auth = smtp.PlainAuth("", m.user, m.password, m.host)
	}
	m.log.Info("mail_send", "to", to, "subject", subject)
	return smtp.SendMail(addr, auth, m.from, []string{to}, []byte(msg))
}

type NoopMailer struct{ log *slog.Logger }

func (m *NoopMailer) Send(to, subject, htmlBody string) error {
	m.log.Info("mail_skipped", "to", to, "subject", subject)
	return nil
}
