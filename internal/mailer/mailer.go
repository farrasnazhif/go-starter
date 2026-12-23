package mailer

import "embed"

const (
	maxRetires = 3
	UserOTP    = "user_otp.tmpl"
)

//go:embed templates/*.tmpl
var FS embed.FS

type Client interface {
	Send(templateFile, username, email string, data any, isSandbox bool) error
}
