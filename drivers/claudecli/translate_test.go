package claudecli

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func translated(t *testing.T, raw string) []run.Event {
	t.Helper()
	var l line
	require.NoError(t, json.Unmarshal([]byte(raw), &l))
	return translate(l, []byte(raw))
}

func TestTranslate_AnAssistantMessageReportsHowBigTheConversationWasForThatCall(t *testing.T) {
	events := translated(t, `{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}],"usage":{"input_tokens":10,"cache_read_input_tokens":90000,"cache_creation_input_tokens":500}}}`)

	require.Equal(t, []run.Event{run.Context{Tokens: 90510}, run.Message{Role: "assistant", Text: "hi"}}, events)
}

func TestTranslate_ASubagentsMessageDoesNotCountAsTheSessionsContext(t *testing.T) {
	events := translated(t, `{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"text","text":"found it"}],"usage":{"input_tokens":5,"cache_read_input_tokens":1000}}}`)

	require.Equal(t, []run.Event{run.Message{Role: "assistant", Text: "found it"}}, events)
}

func TestTranslate_CompactionShowsAsStatusesAndOtherStatusLinesStayQuiet(t *testing.T) {
	require.Equal(t, []run.Event{run.Status{Kind: run.StatusCompacting}}, translated(t, `{"type":"system","subtype":"status","status":"compacting"}`))
	require.Equal(t, []run.Event{run.Status{Kind: run.StatusCompactFail, Detail: "too_few_groups"}}, translated(t, `{"type":"system","subtype":"status","status":null,"compact_result":"failed","compact_error":"too_few_groups"}`))
	require.Equal(t, []run.Event{run.Status{Kind: run.StatusCompacted, Tokens: 123456, Detail: "auto"}}, translated(t, `{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"auto","pre_tokens":123456}}`))
	require.Empty(t, translated(t, `{"type":"system","subtype":"status","status":"requesting"}`))
}

func TestTranslate_AWindowEventWithoutANumberIsMarkedSoAndIsNotAZero(t *testing.T) {
	cases := map[string]struct {
		raw     string
		unknown bool
		value   float64
	}{
		"none":  {`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","resetsAt":4102444800}}`, true, 0},
		"null":  {`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","utilization":null}}`, true, 0},
		"zero":  {`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","utilization":0}}`, false, 0},
		"known": {`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"seven_day","utilization":0.4}}`, false, 0.4},
	}
	for name, c := range cases {
		events := translated(t, c.raw)

		require.Len(t, events, 1, name)
		status, ok := events[0].(run.Status)
		require.True(t, ok, name)
		require.Equal(t, run.StatusWindow, status.Kind, name)
		require.Equal(t, c.unknown, status.NoUtilization, name)
		require.InDelta(t, c.value, status.Utilization, 1e-9, name)
	}
}
