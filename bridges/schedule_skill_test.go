package bridges_test

import (
	"encoding/json/v2"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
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
	bin := t.TempDir()
	check := func(command string) {
		if runtime.GOOS == "windows" {
			t.Skip("the health check example is a POSIX shell script")
		}
		run := exec.CommandContext(t.Context(), "sh", "-c", strings.ReplaceAll(script, exampleSignals, signals))
		curl := []byte("#!/bin/sh\nexit " + command + "\n")
		require.NoError(t, os.WriteFile(filepath.Join(bin, "curl"), curl, 0o700))
		run.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := run.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	for range 3 {
		check("22")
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
		"Three errors": 3, "Big day": 185, "Slow orders": 3.5, "Tiny order": 20, "Huge order": 90,
		"No orders": 1200, "Errors, one fix at a time": 3, "Health check": 3,
	}, read, 0.001)

	check("0")
	left, err := os.ReadFile(health)
	require.NoError(t, err)
	require.Empty(t, left)

	_, words, found := strings.Cut(string(raw), "## Picking lines with where")
	require.True(t, found)
	words, _, _ = strings.Cut(words, "`within` keeps")
	matches := map[string]float64{
		"level=error": 3, "level!=info": 3, "error.code>=500": 3, "total<30": 1, "message~=timeout": 1,
		"event^=pay": 1, "event$=ment": 1, `message=~5\d\d`: 1, "error": 3, "!error": 1,
		"level=error |= level=fatal": 3, `message="out of memory"`: 1, "level=Error": 0, `total="40"`: 0,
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

func TestWatchAndScheduleSkill_TheRequestsAnOwnerMakesCanBeWrittenFromIt(t *testing.T) {
	root := t.TempDir()
	signals := filepath.Join(root, "signals")
	reader := signalfile.New(signals, filepath.Join(root, "copies"))
	require.NoError(t, reader.Prepare())
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	requests := []struct {
		asked string
		input string
		lines []string
		holds bool
	}{{
		asked: "a weekly summary",
		input: `{"name":"Weekly summary","days":["fri"],"time":"16:00","action":"tell","instructions":"Summarise the week."}`,
	}, {
		asked: "3 error lines",
		input: `{"name":"Three errors","every":5,"path":"FILE","rules":[{"measure":"count","where":"level=error","within":15,"operator":">=","number":3}],"action":"tell","instructions":"Read the errors."}`,
		lines: []string{`{"time":"2026-12-24T09:50:00Z","level":"error"}`, `{"time":"2026-12-24T09:55:00Z","level":"error"}`, `{"time":"2026-12-24T09:59:00Z","level":"error"}`},
		holds: true,
	}, {
		asked: "a heartbeat silent for 10 minutes",
		input: `{"name":"Heartbeat","every":1,"path":"FILE","rules":[{"measure":"silence","operator":">","number":600}],"action":"tell","instructions":"The heartbeat stopped."}`,
		lines: []string{`{"time":"2026-12-24T09:45:00Z"}`},
		holds: true,
	}, {
		asked: "p95 over 2000 in the last hour",
		input: `{"name":"Slow p95","every":5,"path":"FILE","rules":[{"measure":"max","field":"p95","within":60,"operator":">","number":2000}],"action":"tell","instructions":"Look at the slow requests."}`,
		lines: []string{`{"time":"2026-12-24T08:00:00Z","p95":9000}`, `{"time":"2026-12-24T09:50:00Z","p95":1500}`},
	}, {
		asked: "error code 500 more than 5 times in an hour",
		input: `{"name":"Many 500s","every":10,"path":"FILE","rules":[{"measure":"count","where":"error.code=500","within":60,"operator":">","number":5}],"action":"tell","instructions":"Look at the 500s."}`,
		lines: slices.Repeat([]string{`{"time":"2026-12-24T09:30:00Z","error":{"code":500}}`}, 6),
		holds: true,
	}, {
		asked: "a job that took over 5 minutes",
		input: `{"name":"Long job","every":10,"path":"FILE","rules":[{"measure":"max","field":"finished_at","minus":"started_at","within":60,"operator":">","number":300}],"action":"tell","instructions":"Say which job was slow."}`,
		lines: []string{`{"time":"2026-12-24T09:50:00Z","started_at":"2026-12-24T09:40:00Z","finished_at":"2026-12-24T09:50:00Z"}`},
		holds: true,
	}, {
		asked: "a health check that clears",
		input: `{"name":"Health","every":5,"path":"FILE","rules":[{"measure":"count","operator":">=","number":1}],"repeat":"once","action":"goal","project":"Shop","instructions":"Fix the service."}`,
		lines: []string{},
	}}

	for i, request := range requests {
		file := filepath.Join(signals, strconv.Itoa(i)+".jsonl")
		require.NoError(t, os.WriteFile(file, []byte(strings.Join(request.lines, "\n")), 0o600))
		var written skillExample
		require.NoError(t, json.Unmarshal([]byte(strings.ReplaceAll(request.input, "FILE", file)), &written, json.RejectUnknownMembers(true)), request.asked)
		spec, err := domain.ParseSchedule(written.input())
		require.NoError(t, err, request.asked)
		if watch := spec.Watch(); watch != nil {
			reading, err := reader.Measure(t.Context(), watch.Path, watch.Rules, now)
			require.NoError(t, err, request.asked)
			require.Equal(t, request.holds, watch.Judge(reading).Holds, "%s: %+v", request.asked, reading.Rules)
		}
	}
}
