package domain_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type phoneKeyCase struct {
	Name         string `json:"name"`
	Line         string `json:"line"`
	Port         int    `json:"port"`
	Command      string `json:"command"`
	ParseRefused string `json:"parse_refused"`
	LineRefused  string `json:"line_refused"`
	WantType     string `json:"want_type"`
	WantComment  string `json:"want_comment"`
	WantLine     string `json:"want_line"`
}

func refusedField(t *testing.T, err error) string {
	t.Helper()
	require.ErrorIs(t, err, domain.ErrInvalid)
	var v *domain.ValidationError
	require.True(t, errors.As(err, &v))
	return v.Field
}

func TestPhoneKey_GoldenCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/phone_keys.json")
	require.NoError(t, err)
	var cases []phoneKeyCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Greater(t, len(cases), 15)

	accepted, refused := 0, 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			key, err := domain.ParsePhoneKey(c.Line)
			if c.ParseRefused != "" {
				refused++
				require.Equal(t, c.ParseRefused, refusedField(t, err))
				return
			}
			require.NoError(t, err)
			line, err := domain.AuthorizedLine(key, c.Port, c.Command)
			if c.LineRefused != "" {
				refused++
				require.Equal(t, c.LineRefused, refusedField(t, err))
				require.Empty(t, line)
				return
			}
			accepted++
			require.NoError(t, err)
			require.Equal(t, c.WantType, key.Type())
			require.Equal(t, c.WantComment, key.Comment())
			require.NotEmpty(t, key.Blob())
			require.Equal(t, c.WantLine, line)
		})
	}
	require.Greater(t, accepted, 3)
	require.Greater(t, refused, 3)
}

func TestAuthorizedLine_RefusesTheZeroKey(t *testing.T) {
	_, err := domain.AuthorizedLine(domain.PhoneKey{}, 52000, "/bin/gate")
	require.Equal(t, "key", refusedField(t, err))
}
