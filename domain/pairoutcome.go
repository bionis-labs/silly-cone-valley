package domain

type PairStatus string

const (
	PairAdded    PairStatus = "added"
	PairAlready  PairStatus = "already"
	PairDeclined PairStatus = "declined"
	PairFailed   PairStatus = "failed"
	PairExpired  PairStatus = "expired"
	PairNoAnswer PairStatus = "no-answer"
	PairNoMatch  PairStatus = "no-match"
)

type PairOutcome struct {
	Status      PairStatus
	PinReplaced bool
}
