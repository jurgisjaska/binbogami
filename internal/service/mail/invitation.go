package mail

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	"github.com/jurgisjaska/binbogami/templates"
)

var invitationTemplate = template.Must(template.ParseFS(templates.FS, "invitation.html"))

// InvitationContent holds template fields for the invitation email.
type InvitationContent struct {
	URL    string
	Sender string
}

// SendInvitation sends an invitation email on behalf of sender.
func (m *Mailer) SendInvitation(sender *user.User, i *invitation.Invitation) error {
	content, err := m.renderInvitation(sender, i)
	if err != nil {
		return err
	}

	return m.send(i.Email, "Invitation", content)
}

func (m *Mailer) renderInvitation(sender *user.User, i *invitation.Invitation) (string, error) {
	url := fmt.Sprintf("http://%s:%d/signup/%s", m.c.Web.Hostname, m.c.Web.Port, i.Id.String())
	content := InvitationContent{
		URL:    url,
		Sender: fmt.Sprintf("%s %s", sender.Name, sender.Surname),
	}

	var b bytes.Buffer
	if err := invitationTemplate.Execute(&b, content); err != nil {
		return "", err
	}

	return b.String(), nil
}
