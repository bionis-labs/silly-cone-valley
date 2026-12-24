package signalfile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/xZhad/jsonldb"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	maxSamples     = 5
	maxSampleRunes = 300
	firstMillis    = 1e11
	lastMillis     = 1e14
)

var (
	timeKeys = []string{"time", "ts", "timestamp", "at", "date"}
	patterns = regexp.MustCompile(`=~("(?:\\.|[^"\\])*"|[^\s()]+)`)
	quoted   = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)
)

func measure(ctx context.Context, copied string, rules []domain.ScheduleRule, written, now time.Time) (domain.ScheduleReading, error) {
	collection, err := jsonldb.Open(copied)
	if err != nil {
		return domain.ScheduleReading{}, fmt.Errorf("signalfile: open the copy: %w", err)
	}
	defer collection.Close()
	reading := domain.ScheduleReading{Lines: collection.Count() - collection.Skipped(), Skipped: collection.Skipped()}
	newest := map[int]jsonldb.Doc{}
	for i, rule := range rules {
		if err := ctx.Err(); err != nil {
			return domain.ScheduleReading{}, err
		}
		docs, err := matching(collection, rule.Where)
		if err != nil {
			return domain.ScheduleReading{}, &domain.ValidationError{Field: ruleField(i, "where"), Reason: "is not a query: " + err.Error()}
		}
		docs, ok := within(docs, rule.Within, now)
		if !ok {
			return domain.ScheduleReading{}, &domain.ValidationError{Field: ruleField(i, "within"), Reason: "the lines have no time, so the last minutes cannot be told apart; add a time field to each line or remove within"}
		}
		if rule.Measure == domain.MeasureSilence && rule.Where != "" && len(docs) > 0 && !slices.ContainsFunc(docs, hasTime) {
			return domain.ScheduleReading{}, &domain.ValidationError{Field: ruleField(i, "measure"), Reason: "the matching lines have no time, so their silence cannot be told from the last write; add a time field to each line or remove where"}
		}
		for _, doc := range docs {
			newest[doc.Line()] = doc
		}
		reading.Rules = append(reading.Rules, rule.Read(value(rule, docs, written, now)))
	}
	lines := slices.Sorted(maps.Keys(newest))
	for _, line := range lines[max(len(lines)-maxSamples, 0):] {
		reading.Samples = append(reading.Samples, sample(newest[line].Raw()))
	}
	return reading, nil
}

func matching(collection *jsonldb.Collection, where string) (docs []jsonldb.Doc, err error) {
	if strings.Contains(quoted.ReplaceAllString(where, ""), `"`) {
		return nil, errors.New("a quote is not closed")
	}
	for _, clause := range patterns.FindAllStringSubmatch(where, -1) {
		var pattern string
		if json.Unmarshal([]byte(clause[1]), &pattern) != nil {
			pattern = strings.Trim(clause[1], `"`)
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return nil, err
		}
	}
	result, err := collection.Query(where)
	if err != nil {
		return nil, err
	}
	return result.Docs(), nil
}

func hasTime(doc jsonldb.Doc) bool {
	_, ok := lineTime(doc)
	return ok
}

func within(docs []jsonldb.Doc, span time.Duration, now time.Time) ([]jsonldb.Doc, bool) {
	if span == 0 || len(docs) == 0 {
		return docs, true
	}
	since := now.Add(-span)
	timed := false
	var kept []jsonldb.Doc
	for _, doc := range docs {
		at, ok := lineTime(doc)
		timed = timed || ok
		if ok && !at.Before(since) {
			kept = append(kept, doc)
		}
	}
	return kept, timed
}

func value(rule domain.ScheduleRule, docs []jsonldb.Doc, written, now time.Time) (float64, bool) {
	switch rule.Measure {
	case domain.MeasureCount:
		return float64(len(docs)), true
	case domain.MeasureSilence:
		return silence(docs, written, now)
	}
	var values []float64
	for _, doc := range docs {
		if number, ok := numberOf(doc, rule.Field, rule.Minus); ok {
			values = append(values, number)
		}
	}
	if len(values) == 0 {
		return 0, false
	}
	switch rule.Measure {
	case domain.MeasureMin:
		return slices.Min(values), true
	case domain.MeasureMax:
		return slices.Max(values), true
	}
	sum := 0.0
	for _, number := range values {
		sum += number
	}
	if rule.Measure == domain.MeasureAvg {
		return sum / float64(len(values)), true
	}
	return sum, true
}

func silence(docs []jsonldb.Doc, written, now time.Time) (float64, bool) {
	if len(docs) == 0 {
		return 0, false
	}
	var last time.Time
	for _, doc := range docs {
		if at, ok := lineTime(doc); ok && at.After(last) {
			last = at
		}
	}
	if last.IsZero() {
		last = written
	}
	return max(now.Sub(last).Seconds(), 0), true
}

func numberOf(doc jsonldb.Doc, field, minus string) (float64, bool) {
	left, ok := doc.Path(field)
	if !ok {
		return 0, false
	}
	if minus == "" {
		return number(left)
	}
	right, ok := doc.Path(minus)
	if !ok {
		return 0, false
	}
	if a, ok := number(left); ok {
		b, ok := number(right)
		return a - b, ok
	}
	a, leftOK := timestamp(left)
	b, rightOK := timestamp(right)
	return a.Sub(b).Seconds(), leftOK && rightOK
}

func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func timestamp(v any) (time.Time, bool) {
	text, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, text)
	return at, err == nil
}

func lineTime(doc jsonldb.Doc) (time.Time, bool) {
	for _, key := range timeKeys {
		v, ok := doc.Get(key)
		if !ok {
			continue
		}
		if at, ok := timestamp(v); ok {
			return at, true
		}
		switch unix, ok := number(v); {
		case !ok || unix <= 0 || unix >= lastMillis:
		case unix >= firstMillis:
			return time.UnixMilli(int64(unix)), true
		default:
			return time.UnixMilli(int64(unix * 1000)), true
		}
	}
	return time.Time{}, false
}

func sample(raw []byte) string {
	text := []rune(strings.ToValidUTF8(string(raw), "\uFFFD"))
	return string(text[:min(len(text), maxSampleRunes)])
}
