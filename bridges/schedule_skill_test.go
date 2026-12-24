package bridges_test

import (
	"encoding/json/v2"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/signalfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
)

const exampleSignals = "/path/to/signals"

var (
	fenced    = regexp.MustCompile("(?s)\n```(json|jsonl|sh)\n(.*?)\n```\n")
	whereWord = regexp.MustCompile("`([^`]+)`")
)

type skillExample struct {
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Every   int      `json:"every"`
	Days    []string `json:"days"`
	Time    string   `json:"time"`
	Path    string   `json:"path"`
	Rules   []struct {
		Measure  string  `json:"measure"`
		Field    string  `json:"field"`
		Minus    string  `json:"minus"`
		Where    string  `json:"where"`
		Within   int     `json:"within"`
		Operator string  `json:"operator"`
		Number   float64 `json:"number"`
	} `json:"rules"`
	Repeat       string `json:"repeat"`
	Action       string `json:"action"`
	Instructions string `json:"instructions"`
}

func (e skillExample) input() domain.ScheduleInput {
	in := domain.ScheduleInput{Name: e.Name, Every: e.Every, Days: e.Days, Time: e.Time, Path: e.Path, Repeat: e.Repeat, Action: e.Action, Instructions: e.Instructions}
	if e.Project != "" {
		in.Project = "5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b10"
	}
	for _, r := range e.Rules {
		in.Rules = append(in.Rules, domain.ScheduleRuleInput{Measure: r.Measure, Field: r.Field, Minus: r.Minus, Where: r.Where, Within: r.Within, Op: r.Operator, Number: r.Number})
	}
	return in
}

func TestWatchAndScheduleSkill_EveryExampleWorksAsItIsWritten(t *testing.T) {
	raw, err := fs.ReadFile(skillfs.Shipped(), "watch-and-schedule/references/examples.md")
	require.NoError(t, err)
	root := t.TempDir()
	signals := filepath.Join(root, "signals")
	reader := signalfile.New(signals, filepath.Join(root, "copies"))
	require.NoError(t, reader.Prepare())
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	var examples []skillExample
	var script string
	for _, block := range fenced.FindAllStringSubmatch(string(raw), -1) {
		switch block[1] {
		case "jsonl":
			require.NoError(t, os.WriteFile(filepath.Join(signals, "shop.jsonl"), []byte(block[2]+"\n"), 0o600))
		case "sh":
			script = block[2]
		case "json":
			var example skillExample
			require.NoError(t, json.Unmarshal([]byte(strings.ReplaceAll(block[2], exampleSignals, signals)), &example, json.RejectUnknownMembers(true)), block[2])
			examples = append(examples, example)
		}
	}

	health := filepath.Join(signals, "health.jsonl")
	check := func(command string) {
		if runtime.GOOS == "windows" {
			t.Skip("the health check example is a POSIX shell script")
		}
		run := exec.CommandContext(t.Context(), "sh", "-c", script)
		run.Env = []string{"PATH=/usr/bin:/bin", "SIGNALS=" + signals, "CHECK=" + command}
		out, err := run.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	for range 3 {
		check("false")
	}

	read := map[string]float64{}
	for _, example := range examples {
		spec, err := domain.ParseSchedule(example.input())
		require.NoError(t, err, example.Name)
		watch := spec.Watch()
		if watch == nil {
			continue
		}
		at := now
		if watch.Path == health {
			at = time.Now()
		}
		reading, err := reader.Measure(t.Context(), watch.Path, watch.Rules, at)
		require.NoError(t, err, example.Name)
		require.Zero(t, reading.Skipped, example.Name)
		require.True(t, watch.Judge(reading).Holds, "%s does not hold on the sample: %+v", example.Name, reading.Rules)
		read[example.Name] = reading.Rules[0].Value
	}
	require.Len(t, examples, 9)
	require.InDeltaMapValues(t, map[string]float64{
		"Errors": 2, "Big day": 150, "Slow orders": 11.0 / 3, "Tiny order": 20, "Huge order": 90,
		"No orders": 1200, "Errors, one fix at a time": 2, "Health check": 3,
	}, read, 0.001)

	check("true")
	left, err := os.ReadFile(health)
	require.NoError(t, err)
	require.Empty(t, left)

	_, words, found := strings.Cut(string(raw), "## Picking lines with where")
	require.True(t, found)
	words, _, _ = strings.Cut(words, "`within` keeps")
	matches := map[string]float64{
		"level=error": 2, "level!=info": 2, "error.code>=500": 2, "total<30": 1, "message~=timeout": 1,
		"event^=pay": 1, "event$=ment": 1, `message=~5\d\d`: 1, "error": 2, "!error": 1,
		"level=error |= level=fatal": 2, `message="out of memory"`: 1,
	}
	var named []string
	for line := range strings.SplitSeq(words, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		for _, word := range whereWord.FindAllStringSubmatch(line, -1) {
			if word[1] == "( )" {
				continue
			}
			named = append(named, word[1])
			reading, err := reader.Measure(t.Context(), filepath.Join(signals, "shop.jsonl"), []domain.ScheduleRule{{Measure: domain.MeasureCount, Where: word[1], Op: domain.AtLeastNumber, Number: 1}}, now)
			require.NoError(t, err, word[1])
			require.Equal(t, matches[word[1]], reading.Rules[0].Value, word[1])
		}
	}
	require.Len(t, named, len(matches))
}
