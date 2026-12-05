package mail

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMailer_RenderInvitation(t *testing.T) {
	invID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	tests := []struct {
		name    string
		sender  *user.User
		inv     *invitation.Invitation
		wantSub []string
	}{
		{
			name: "Valid invitation message rendering",
			sender: &user.User{
				Name:    "Jack",
				Surname: "O'Neil",
			},
			inv: &invitation.Invitation{
				Id: &invID,
			},
			wantSub: []string{
				"Jack O&#39;Neil invited you to join personal finance management tool.",
				"http://localhost:8080/signup/00000000-0000-0000-0000-000000000002",
				"cid:logo.png",
				"You've Been Invited",
				"#206bc4",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &Mailer{
				c: &internal.Config{
					Web: &internal.URI{
						Hostname: "localhost",
						Port:     8080,
					},
				},
			}

			msg, err := svc.renderInvitation(tt.sender, tt.inv)
			require.NoError(t, err)
			for _, sub := range tt.wantSub {
				assert.Contains(t, msg, sub)
			}
		})
	}
}
