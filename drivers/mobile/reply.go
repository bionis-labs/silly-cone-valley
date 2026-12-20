package mobile

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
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
