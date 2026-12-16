package domain

import "time"

type Owner struct{ look Look }

func RestoreOwner(look Look) Owner { return Owner{look: look} }

func (o Owner) Look() Look { return o.look }

func (o Owner) ChangeLook(look Look, at time.Time) (Owner, []Event) {
	if o.look.Equal(look) {
		return o, nil
	}
	return Owner{look: look}, []Event{OwnerLookSet{Look: look, At: at}}
}

type OwnerLookSet struct {
	Look Look
	At   time.Time
}

func (OwnerLookSet) EventName() string { return "owner.look_set" }

func (e OwnerLookSet) OccurredAt() time.Time { return e.At }
