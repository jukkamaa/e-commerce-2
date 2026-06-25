// Package service contains core business logic layer handlers. It orchestrates database
// repository operations, credential hashing, JWT payload generation, and encryption operations.
package service

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/smtp"
	"sync"

	"ecommerce/internal/config"
)

// SentEmailMock represents a captured email in test mode.
type SentEmailMock struct {
	ToEmail   string
	EmailType string
	OrderID   string
	Token     string
}

// SentEmails records sent emails for testing assertions.
var SentEmails []SentEmailMock
var SentEmailsMu sync.Mutex

// MailService defines the interface contract for sending transactional emails (like password resets and email verification).
type MailService interface {
	SendPasswordResetEmail(toEmail, resetToken string) error
	SendVerificationEmail(toEmail, verifyToken string) error
	SendOrderConfirmationEmail(toEmail, orderID string) error
	SendPaymentFailedEmail(toEmail, orderID string) error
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
	if s.cfg.SMTPHost == "" || s.cfg.AppEnv == "test" {
		log.Printf("SMTPHost is not configured or in test mode, capturing SendPasswordResetEmail to %s", toEmail)
		SentEmailsMu.Lock()
		SentEmails = append(SentEmails, SentEmailMock{
			ToEmail:   toEmail,
			EmailType: "PASSWORD_RESET",
			Token:     resetToken,
		})
		SentEmailsMu.Unlock()
		return nil
	}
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
	if s.cfg.SMTPHost == "" || s.cfg.AppEnv == "test" {
		log.Printf("SMTPHost is not configured or in test mode, capturing SendVerificationEmail to %s", toEmail)
		SentEmailsMu.Lock()
		SentEmails = append(SentEmails, SentEmailMock{
			ToEmail:   toEmail,
			EmailType: "VERIFICATION",
			Token:     verifyToken,
		})
		SentEmailsMu.Unlock()
		return nil
	}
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

// SendOrderConfirmationEmail sends an email to the user confirming their order.
func (s *mailService) SendOrderConfirmationEmail(toEmail, orderID string) error {
	if s.cfg.SMTPHost == "" || s.cfg.AppEnv == "test" {
		log.Printf("SMTPHost is not configured or in test mode, capturing SendOrderConfirmationEmail to %s", toEmail)
		SentEmailsMu.Lock()
		SentEmails = append(SentEmails, SentEmailMock{
			ToEmail:   toEmail,
			EmailType: "ORDER_CONFIRMATION",
			OrderID:   orderID,
		})
		SentEmailsMu.Unlock()
		return nil
	}
	subject := fmt.Sprintf("Subject: Order Confirmation - Order #%s\n", orderID)
	mime := "MIME-version: 1.0;\nContent-Type: text/html; charset=\"UTF-8\";\n\n"

	tmpl := `
	<h1>Order Confirmed!</h1>
	<p>Thank you for your purchase. We have received your order.</p>
	<p><strong>Order ID:</strong> {{.OrderID}}</p>
	<p>We will send another email as soon as your package has shipped.</p>
	`

	t, err := template.New("order_confirm").Parse(tmpl)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := t.Execute(&body, struct{ OrderID string }{OrderID: orderID}); err != nil {
		return err
	}

	msg := []byte(subject + mime + body.String())
	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)

	return smtp.SendMail(addr, nil, s.cfg.SMTPFrom, []string{toEmail}, msg)
}

// SendPaymentFailedEmail sends an email notifying the user of payment failure.
func (s *mailService) SendPaymentFailedEmail(toEmail, orderID string) error {
	if s.cfg.SMTPHost == "" || s.cfg.AppEnv == "test" {
		log.Printf("SMTPHost is not configured or in test mode, capturing SendPaymentFailedEmail to %s", toEmail)
		SentEmailsMu.Lock()
		SentEmails = append(SentEmails, SentEmailMock{
			ToEmail:   toEmail,
			EmailType: "PAYMENT_FAILED",
			OrderID:   orderID,
		})
		SentEmailsMu.Unlock()
		return nil
	}
	subject := fmt.Sprintf("Subject: Payment Failed - Order #%s\n", orderID)
	mime := "MIME-version: 1.0;\nContent-Type: text/html; charset=\"UTF-8\";\n\n"

	tmpl := `
	<h1>Payment Failed</h1>
	<p>Unfortunately, the payment for your order could not be processed.</p>
	<p><strong>Order ID:</strong> {{.OrderID}}</p>
	<p>Please return to the checkout page and try again with a different payment method.</p>
	`

	t, err := template.New("payment_failed").Parse(tmpl)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	if err := t.Execute(&body, struct{ OrderID string }{OrderID: orderID}); err != nil {
		return err
	}

	msg := []byte(subject + mime + body.String())
	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)

	return smtp.SendMail(addr, nil, s.cfg.SMTPFrom, []string{toEmail}, msg)
}
