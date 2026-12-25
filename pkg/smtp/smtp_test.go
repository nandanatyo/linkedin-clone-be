package email

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEmailBodiesEscapeTheUserSuppliedName(t *testing.T) {
	const name = `<a href="https://evil.test">click</a>`

	for _, body := range []string{verificationBody(name, "123456"), passwordResetBody(name, "123456")} {
		assert.NotContains(t, body, "<a href")
		assert.Contains(t, body, "&lt;a href")
		assert.Contains(t, body, "123456")
	}
}
