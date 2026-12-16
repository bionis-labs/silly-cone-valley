package vaultfs

var ChangedPaths = changedPaths

var FailureReason = func(err error) string { return failureOf(err).Reason }

func UnfinishedError(reason string) error { return &unfinishedError{reason: reason} }

func LockedError() error { return &gitError{stderr: "index.lock exists"} }

func OnBeforeRename(do func()) (restore func()) {
	beforeRename = do
	return func() { beforeRename = func() {} }
}
