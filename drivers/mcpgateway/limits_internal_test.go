package mcpgateway

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSchemas_TellAPersonaTheSameLimitsTheEngineKeeps(t *testing.T) {
	request := func(what, why string) error {
		_, err := domain.ParseWorkRequest(what, why, "")
		return err
	}
	for name, tt := range map[string]struct {
		schema, property string
		take             func(text string) error
	}{
		"what a request asks": {workRequestSchema, "what", func(text string) error { return request(text, "") }},
		"why a request asks":  {workRequestSchema, "why", func(text string) error { return request("Do it", text) }},
		"a consult's question": {consultSchema, "ask", func(text string) error {
			_, err := domain.ParseConsults([]domain.ConsultInput{{Role: "architect", Ask: text}}, domain.KindCode, domain.RoleBuilder)
			return err
		}},
		"the reason of a review level": {reviewProperty, "reason", func(text string) error {
			_, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: "light", Reason: text}, domain.ChosenByHost)
			return err
		}},
	} {
		found := regexp.MustCompile(`"` + tt.property + `":\{"type":"string","maxLength":(\d+)`).FindStringSubmatch(tt.schema)
		require.Len(t, found, 2, name)
		most, err := strconv.Atoi(found[1])
		require.NoError(t, err)
		require.NoError(t, tt.take(strings.Repeat("a", most)), name)
		require.Error(t, tt.take(strings.Repeat("a", most+1)), name)
	}
	require.Contains(t, ownerShareSchema, `"files":{"type":"array","maxItems":`+strconv.Itoa(domain.MaxShareFiles))
	require.Contains(t, ownerShareSchema, `"note":{"type":"string","maxLength":`+strconv.Itoa(domain.MaxShareNote))
}
