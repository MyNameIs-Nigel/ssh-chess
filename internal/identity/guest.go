package identity

import "errors"

// ErrGuestRequiresKey is an explicit refusal of any guest assertion by a trusted proxy.
var ErrGuestRequiresKey = errors.New("GAMBIT requires an SSH key")

func GuestRequiresKeyMessage() string {
	return "GAMBIT requires an SSH key. Reconnect with a key to play.\r\n"
}
