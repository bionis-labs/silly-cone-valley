package domain

import (
	"fmt"
	"log/slog"
)

const hiddenSecret = "<hidden>"

type Secret struct{ value string }

func NewSecret(value string) Secret { return Secret{value: value} }

func (s Secret) Reveal() string { return s.value }

func (s Secret) Empty() bool { return s.value == "" }

func (Secret) String() string { return hiddenSecret }

func (Secret) GoString() string { return hiddenSecret }

func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + hiddenSecret + `"`), nil }

func (Secret) MarshalText() ([]byte, error) { return []byte(hiddenSecret), nil }

func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(hiddenSecret)) }

func (Secret) LogValue() slog.Value { return slog.StringValue(hiddenSecret) }
