package mail

import (
	"io"

	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/templates"
	"gopkg.in/gomail.v2"
)

const logoFilename = "logo.png"

// Mailer manages SMTP email delivery using embedded templates and assets.
type Mailer struct {
	d *gomail.Dialer
	c *internal.Config
}

// CreateMailer initializes a Mailer with an SMTP dialer configured from c.
func CreateMailer(c *internal.Config) *Mailer {
	var dialer *gomail.Dialer
	if c != nil && c.Mail != nil && c.Mail.Connection != nil {
		dialer = gomail.NewDialer(
			c.Mail.Connection.Hostname,
			c.Mail.Connection.Port,
			c.Mail.Connection.Username,
			c.Mail.Connection.Password,
		)
	}

	return &Mailer{d: dialer, c: c}
}

func (m *Mailer) buildMessage(to, subject, htmlBody string) *gomail.Message {
	message := gomail.NewMessage()
	message.SetHeader("From", m.c.Mail.Sender)
	message.SetHeader("To", to)
	message.SetHeader("Subject", subject)
	message.SetBody("text/html", htmlBody)
	message.Embed(logoFilename, gomail.SetCopyFunc(func(w io.Writer) error {
		_, err := w.Write(templates.Logo)
		return err
	}))

	return message
}

func (m *Mailer) send(to, subject, htmlBody string) error {
	return m.d.DialAndSend(m.buildMessage(to, subject, htmlBody))
}
