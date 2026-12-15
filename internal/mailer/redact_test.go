package mailer

import (
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedactAddresses(t *testing.T) {
	cause := &net.OpError{Op: "dial", Err: errors.New("550 5.1.1 <jane.doe+blog@example.com>: Recipient address rejected; also bob@mail.example.org")}

	err := redactAddresses(cause)
	assert.Equal(t, "dial: 550 5.1.1 <[address]>: Recipient address rejected; also [address]", err.Error())
	assert.NotContains(t, err.Error(), "@")

	var netErr net.Error
	assert.True(t, errors.As(err, &netErr), "still a network error underneath")
}
