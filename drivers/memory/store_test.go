package memory_test

import (
	"testing"

	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func TestStore_Contract(t *testing.T) {
	contract.Run(t, func(t *testing.T) contract.Store { return memory.NewStore() })
}

func TestStore_ChainContract(t *testing.T) {
	contract.Chain(t, func(t *testing.T) (contract.Store, contract.Tamper) {
		s := memory.NewStore()
		return s, memory.NewTamperer(s)
	})
}
