package mail

import (
	"bytes"
	"testing"

	"github.com/jurgisjaska/binbogami/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateMailer(t *testing.T) {
	tests := []struct {
		name     string
		config   *internal.Config
		wantNilD bool
		wantHost string
		wantPort int
		wantUser string
		wantPass string
	}{
		{
			name: "valid mail configuration",
			config: &internal.Config{
				Mail: &internal.Mail{
					Sender: "sgc@cheyenne.af.mil",
					Connection: &internal.Connection{
						Hostname: "smtp.cheyenne.af.mil",
						Port:     587,
						Username: "sg1@cheyenne.af.mil",
						Password: "dial-the-gate",
					},
				},
			},
			wantHost: "smtp.cheyenne.af.mil",
			wantPort: 587,
			wantUser: "sg1@cheyenne.af.mil",
			wantPass: "dial-the-gate",
		},
		{
			name: "empty mail configuration",
			config: &internal.Config{
				Mail: &internal.Mail{
					Connection: &internal.Connection{},
				},
			},
		},
		{
			name:     "nil mail configuration",
			config:   &internal.Config{},
			wantNilD: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := CreateMailer(tt.config)
			require.NotNil(t, m)
			assert.Same(t, tt.config, m.c)

			if tt.wantNilD {
				assert.Nil(t, m.d)
				return
			}

			require.NotNil(t, m.d)
			assert.Equal(t, tt.wantHost, m.d.Host)
			assert.Equal(t, tt.wantPort, m.d.Port)
			assert.Equal(t, tt.wantUser, m.d.Username)
			assert.Equal(t, tt.wantPass, m.d.Password)
		})
	}
}

func TestBuildMessage_EmbedsLogo(t *testing.T) {
	m := CreateMailer(&internal.Config{
		Mail: &internal.Mail{
			Sender: "sgc@cheyenne.af.mil",
		},
	})

	message := m.buildMessage("daniel.jackson@cheyenne.af.mil", "Reset Password", `<img src="cid:logo.png" />`)

	var buf bytes.Buffer
	_, err := message.WriteTo(&buf)
	require.NoError(t, err)

	raw := buf.String()
	assert.Contains(t, raw, "From: sgc@cheyenne.af.mil")
	assert.Contains(t, raw, "To: daniel.jackson@cheyenne.af.mil")
	assert.Contains(t, raw, "Subject: Reset Password")
	assert.Contains(t, raw, `Content-Type: image/png; name="logo.png"`)
	assert.Contains(t, raw, `Content-Disposition: inline; filename="logo.png"`)
	assert.Contains(t, raw, "Content-ID: <logo.png>")
}
