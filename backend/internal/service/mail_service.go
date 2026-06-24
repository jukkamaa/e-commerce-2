// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"bytes"
	"fmt"
	"html/template"
	"net/smtp"

	"ecommerce/internal/config"
)

// MailService defines the interface contract for sending transactional emails (like password resets and email verification).
type MailService interface {
	SendPasswordResetEmail(toEmail, resetToken string) error
	SendVerificationEmail(toEmail, verifyToken string) error
}

// mailService is the concrete implementation of the MailService interface using SMTP.
type mailService struct {
	cfg config.Config // Application configurations containing SMTP connection settings.
}

// NewMailService constructs and returns a MailService instance.
func NewMailService(cfg config.Config) MailService {
	return &mailService{cfg: cfg}
}

// SendPasswordResetEmail constructs and sends a password recovery email to a user.
// It compiles an HTML template embedding the password reset hyperlink and sends it via net/smtp.
func (s *mailService) SendPasswordResetEmail(toEmail, resetToken string) error {
	resetLink := fmt.Sprintf("%s/reset-password?token=%s", s.cfg.WebOrigin, resetToken)

	subject := "Subject: Password Reset Request\n"
	mime := "MIME-version: 1.0;\nContent-Type: text/html; charset=\"UTF-8\";\n\n"

	tmpl := `
	<h1>Password Reset</h1>
	<p>We received a request to reset your password.</p>
	<p>Click <a href="{{.ResetLink}}">here</a> to reset it.</p>
	<p>If you didn't request a password reset, you can safely ignore this email.</p>
	`

	t, err := template.New("reset").Parse(tmpl)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := t.Execute(&body, struct{ ResetLink string }{ResetLink: resetLink}); err != nil {
		return err
	}

	msg := []byte(subject + mime + body.String())
	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)

	return smtp.SendMail(addr, nil, s.cfg.SMTPFrom, []string{toEmail}, msg)
}

// SendVerificationEmail constructs and sends a registration verification email to a new user.
// It compiles an HTML template embedding the verification hyperlink and sends it via net/smtp.
func (s *mailService) SendVerificationEmail(toEmail, verifyToken string) error {
	verifyLink := fmt.Sprintf("%s/verify-email?token=%s", s.cfg.WebOrigin, verifyToken)

	subject := "Subject: Verify Your Email\n"
	mime := "MIME-version: 1.0;\nContent-Type: text/html; charset=\"UTF-8\";\n\n"

	tmpl := `
	<h1>Email Verification</h1>
	<p>Thanks for registering!</p>
	<p>Click <a href="{{.VerifyLink}}">here</a> to verify your email address.</p>
	`

	t, err := template.New("verify").Parse(tmpl)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := t.Execute(&body, struct{ VerifyLink string }{VerifyLink: verifyLink}); err != nil {
		return err
	}

	msg := []byte(subject + mime + body.String())
	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)

	return smtp.SendMail(addr, nil, s.cfg.SMTPFrom, []string{toEmail}, msg)
}
