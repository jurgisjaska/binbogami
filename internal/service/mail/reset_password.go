package mail

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/password"
	"github.com/jurgisjaska/binbogami/templates"
)

var resetPasswordTemplate = template.Must(template.ParseFS(templates.FS, "reset_password.html"))

// SendResetPassword sends a password reset email to the given user.
func (m *Mailer) SendResetPassword(u *user.User, pr *password.Reset) error {
	content, err := m.renderResetPassword(u.Name, &pr.Id)
	if err != nil {
		return err
	}

	return m.send(u.Email, "Reset Password", content)
}

func (m *Mailer) renderResetPassword(name string, id *uuid.UUID) (string, error) {
	// password must be sent to the client apps
	// in this case send it to the web application
	url := fmt.Sprintf("http://%s:%d/reset-password/%s", m.c.Web.Hostname, m.c.Web.Port, id.String())
	content := struct {
		Name string
		URL  string
	}{
		Name: name,
		URL:  url,
	}

	var b bytes.Buffer
	if err := resetPasswordTemplate.Execute(&b, content); err != nil {
		return "", err
	}

	return b.String(), nil
}
