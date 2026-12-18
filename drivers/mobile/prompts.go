package mobile

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	replyCancelled   = "cancelled"
	replyInterrupted = "interrupted"
	replyInvalidated = "invalidated"
	replyNotEnrolled = "not_enrolled"
)

type vaultReply struct {
	OK      bool   `json:"ok"`
	Value   string `json:"value"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

func decodeReply(text string) (string, error) {
	var reply vaultReply
	if err := json.Unmarshal([]byte(text), &reply); err != nil {
		return "", errors.New("The phone's key vault gave an answer the app does not understand.")
	}
	if reply.OK {
		return reply.Value, nil
	}
	switch reply.Error {
	case replyCancelled:
		return "", domain.ErrUserCancelled
	case replyInterrupted:
		return "", domain.ErrPromptInterrupted
	case replyInvalidated:
		return "", domain.ErrKeyInvalidated
	case replyNotEnrolled:
		return "", errors.New("Set up a fingerprint or face unlock on this phone, then try again.")
	}
	return "", fmt.Errorf("The phone's key vault failed: %s", reply.Message)
}

func decodeSignature(text string) ([]byte, error) {
	value, err := decodeReply(text)
	if err != nil {
		return nil, err
	}
	der, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(der) == 0 {
		return nil, errors.New("The phone's key vault gave a signature the app does not understand.")
	}
	return der, nil
}

type promptResult struct {
	der []byte
	err error
}

type promptRegistry struct {
	mu      sync.Mutex
	last    uint64
	waiting map[string]chan promptResult
}

func (r *promptRegistry) open() (string, <-chan promptResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waiting == nil {
		r.waiting = map[string]chan promptResult{}
	}
	r.last++
	id := "p" + strconv.FormatUint(r.last, 10)
	results := make(chan promptResult, 1)
	r.waiting[id] = results
	return id, results
}

func (r *promptRegistry) complete(id string, text string) bool {
	r.mu.Lock()
	results, ok := r.waiting[id]
	delete(r.waiting, id)
	r.mu.Unlock()
	if !ok {
		return false
	}
	der, err := decodeSignature(text)
	results <- promptResult{der: der, err: err}
	return true
}

func (r *promptRegistry) close(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.waiting, id)
}
