package domain

import "errors"

var ErrUserCancelled = errors.New("You cancelled the sign-in, so nothing connected.")

var ErrHostKeyChanged = errors.New("The host key changed since you first connected, so nothing connected. Remove the saved host and add it again only if you know the host was reinstalled.")

var ErrKeyNotAuthorized = errors.New("The host did not accept this phone's key, so nothing connected. Check the user name in the saved host, and that the phone was added in the desktop app's Settings, Phone section.")

var ErrEngineNotRunning = errors.New("Silly-Cone Valley is not running on the Mac. Start it there, then try again.")

var ErrKeyInvalidated = errors.New("The phone's fingerprints or face unlock changed, so the key no longer works. Pair this phone again from the connections page.")

var ErrPromptTimedOut = errors.New("The sign-in timed out before you confirmed it, so nothing connected.")

var ErrPromptInterrupted = errors.New("The sign-in closed before you confirmed it, so nothing connected.")
