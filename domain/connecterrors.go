package domain

import "errors"

var ErrHostKeyChanged = errors.New("The host key changed since you first connected, so nothing connected. Remove the saved host and add it again only if you know the host was reinstalled.")

var ErrKeyNotAuthorized = errors.New("The host did not accept this phone's key, so nothing connected. Check the user name in the saved host, and that this phone is paired with this Mac.")

var ErrEngineNotRunning = errors.New("Silly-Cone Valley is not running on the Mac. Start it there, then try again.")
