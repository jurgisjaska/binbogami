package mail

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMailer_RenderResetPassword(t *testing.T) {
	tests := []struct {
		name     string
		userName string
		id       uuid.UUID
		wantSub  []string
	}{
		{
			name:     "Valid reset message rendering",
			userName: "Jonas Quinn",
			id:       uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			wantSub: []string{
				"Dear Jonas Quinn,",
				"http://localhost:8080/reset-password/00000000-0000-0000-0000-000000000001",
				"cid:logo.png",
				"Reset Your Password",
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

			msg, err := svc.renderResetPassword(tt.userName, &tt.id)
			require.NoError(t, err)
			for _, sub := range tt.wantSub {
				assert.Contains(t, msg, sub)
			}
		})
	}
}
