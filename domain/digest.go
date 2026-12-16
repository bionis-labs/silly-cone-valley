package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

func digest(lists ...[]string) string {
	sum := sha256.New()
	for _, list := range lists {
		sum.Write([]byte(strconv.Itoa(len(list)) + ";"))
		for _, text := range list {
			sum.Write([]byte(strconv.Itoa(len(text)) + ":" + text))
		}
	}
	return hex.EncodeToString(sum.Sum(nil))
}
