package mailer

import (
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedactAddresses(t *testing.T) {
	cause := &net.OpError{Op: "dial", Err: errors.New("550 5.1.1 <jane.doe+blog@example.com>: Recipient address rejected; also bob@mail.example.org")}

	err := redactAddresses(cause, "jane.doe+blog@example.com")
	assert.Equal(t, "dial: 550 5.1.1 <[address]>: Recipient address rejected; also [address]", err.Error())
	assert.NotContains(t, err.Error(), "@")

	var netErr net.Error
	assert.True(t, errors.As(err, &netErr), "still a network error underneath")
}

func TestRedactUnusualAddresses(t *testing.T) {
	for message, to := range map[string]string{
		"550 <o'brien@example.com>: no such user":    "o'brien@example.com",
		`550 <"jane doe"@example.com>: no such user`: `"jane doe"@example.com`,
		"550 user unknown: x!y%z@example.com":        "",
	} {
		err := redactAddresses(errors.New(message), to)
		assert.NotContains(t, err.Error(), "@", message)
		assert.NotContains(t, err.Error(), "brien", message)
		assert.NotContains(t, err.Error(), "jane", message)
	}
}
