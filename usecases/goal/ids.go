package goal

import (
	"crypto/sha256"
	"uuid"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func taskIDFor(goal domain.GoalID, plan domain.Plan, key domain.PlanKey) domain.TaskID {
	sum := sha256.Sum256([]byte("scv-goal-task\x00" + goal.String() + "\x00" + plan.Fingerprint() + "\x00" + key.String()))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = id[6]&0x0f | 0x50
	id[8] = id[8]&0x3f | 0x80
	return domain.TaskID(id.String())
}
