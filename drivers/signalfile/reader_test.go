package signalfile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/signalfile"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

type fixture struct {
	reader  *signalfile.Reader
	signals string
	copies  string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	f := fixture{signals: filepath.Join(root, "signals"), copies: filepath.Join(root, "copies")}
	f.reader = signalfile.New(f.signals, f.copies)
	require.NoError(t, f.reader.Prepare())
	return f
}

func (f fixture) write(t *testing.T, lines ...string) string {
	t.Helper()
	file := filepath.Join(f.signals, "errors.jsonl")
	require.NoError(t, os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return file
}

func (f fixture) measure(t *testing.T, file string, rules ...domain.ScheduleRule) domain.ScheduleReading {
	t.Helper()
	reading, err := f.reader.Measure(t.Context(), file, rules, now)
	require.NoError(t, err)
	left, err := os.ReadDir(f.copies)
	require.NoError(t, err)
	require.Empty(t, left)
	return reading
}

func rule(measure domain.ScheduleMeasure, op domain.ScheduleOperator, number float64) domain.ScheduleRule {
	return domain.ScheduleRule{Measure: measure, Op: op, Number: number}
}

func over(measure domain.ScheduleMeasure, field, minus string) domain.ScheduleRule {
	return domain.ScheduleRule{Measure: measure, Field: field, Minus: minus, Op: domain.OverNumber}
}

func count(where string, within time.Duration) domain.ScheduleRule {
	return domain.ScheduleRule{Measure: domain.MeasureCount, Where: where, Within: within, Op: domain.AtLeastNumber, Number: 3}
}

func known(value float64, holds bool) domain.RuleReading {
	return domain.RuleReading{Value: value, Known: true, Holds: holds}
}

func TestMeasure_CountsTheMatchingLinesAndTheBrokenOnes(t *testing.T) {
	f := newFixture(t)
	file := f.write(t,
		`{"level":"error","error":{"code":500}}`,
		``,
		`not json`,
		`{"level":"info"}`,
		`[1,2]`,
		`{"level":"error","error":{"code":404}}`,
		`{"level":"error","error":{"code":500}}`,
		`{"level":"error","error":{"co`,
	)

	got := f.measure(t, file, count("level=error", 0), count("error.code=500 level=error", 0), count("", 0))

	require.Equal(t, []domain.RuleReading{known(3, true), known(2, false), known(4, true)}, got.Rules)
	require.Equal(t, 4, got.Lines)
	require.Equal(t, 3, got.Skipped)
}

func TestMeasure_ReadsNumbersFromAFieldAndDifferences(t *testing.T) {
	f := newFixture(t)
	file := f.write(t,
		`{"ms":10,"job":{"done":"2026-12-24T10:00:30Z","start":"2026-12-24T10:00:00Z","end":50,"begin":20}}`,
		`{"ms":30,"job":{"done":"2026-12-24T10:02:00+01:00","start":"2026-12-24T09:00:00Z","end":10,"begin":1}}`,
		`{"ms":"fast","job":{"done":"2026-12-24T10:00:00Z","start":5}}`,
		`{"other":1}`,
	)

	got := f.measure(t, file,
		over(domain.MeasureSum, "ms", ""), over(domain.MeasureAvg, "ms", ""), over(domain.MeasureMin, "ms", ""), over(domain.MeasureMax, "ms", ""),
		over(domain.MeasureSum, "job.end", "job.begin"), over(domain.MeasureSum, "job.done", "job.start"),
		over(domain.MeasureSum, "nothing", ""), over(domain.MeasureAvg, "ms", "nothing"),
	)

	require.Equal(t, []domain.RuleReading{
		known(40, true), known(20, true), known(10, true), known(30, true),
		known(39, true), known(150, true),
		{}, {},
	}, got.Rules)
}

func TestMeasure_WithinKeepsTheLastMinutesByTheLinesOwnTime(t *testing.T) {
	recent, old := now.Add(-5*time.Minute), now.Add(-20*time.Minute)
	for _, key := range []string{"time", "ts", "timestamp", "at", "date"} {
		for name, format := range map[string]func(time.Time) string{
			"rfc3339": func(at time.Time) string {
				return `"` + at.In(time.FixedZone("x", 3600)).Format(time.RFC3339Nano) + `"`
			},
			"seconds": func(at time.Time) string { return fmt.Sprint(at.Unix()) },
			"millis":  func(at time.Time) string { return fmt.Sprint(at.UnixMilli()) },
		} {
			f := newFixture(t)
			file := f.write(t,
				fmt.Sprintf(`{%q:%s}`, key, format(old)),
				fmt.Sprintf(`{%q:%s}`, key, format(recent)),
				`{"no":"time"}`,
				fmt.Sprintf(`{%q:%s}`, key, format(now)),
			)

			got := f.measure(t, file, count("", 10*time.Minute), rule(domain.MeasureSilence, domain.OverNumber, 60))

			require.Equal(t, []domain.RuleReading{known(2, false), known(0, false)}, got.Rules, key+" "+name)
		}
	}
}

func TestMeasure_RefusesWithinWhenNoMatchingLineHasATime(t *testing.T) {
	f := newFixture(t)
	file := f.write(t, `{"n":1}`, `{"n":2,"time":"soon"}`, `{"level":"info","time":"2026-12-24T11:59:00Z"}`)

	_, err := f.reader.Measure(t.Context(), file, []domain.ScheduleRule{count("", 0), count("n>0", time.Minute)}, now)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.EqualError(t, err, "rules[1].within: the lines have no time, so the last minutes cannot be told apart; add a time field to each line or remove within")

	got := f.measure(t, file, count("n=9", time.Minute), count("", 10*time.Minute))

	require.Equal(t, []domain.RuleReading{known(0, false), known(1, false)}, got.Rules)
}

func TestMeasure_RefusesSilenceOfFilteredLinesWithoutATime(t *testing.T) {
	f := newFixture(t)
	file := f.write(t, `{"job":"backup"}`, `{"job":"other","time":"2026-12-24T11:59:00Z"}`)
	backup := rule(domain.MeasureSilence, domain.OverNumber, 60)
	backup.Where = "job=backup"

	_, err := f.reader.Measure(t.Context(), file, []domain.ScheduleRule{backup}, now)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.EqualError(t, err, "rules[0].measure: the matching lines have no time, so their silence cannot be told from the last write; add a time field to each line or remove where")
}

func TestMeasure_SilenceIsTheSecondsSinceTheNewestMatchingLine(t *testing.T) {
	f := newFixture(t)
	file := f.write(t,
		`{"job":"backup","time":"2026-12-24T11:58:00Z"}`,
		`{"job":"backup","time":"2026-12-24T11:00:00Z"}`,
		`{"job":"other","time":"2026-12-24T11:59:59Z"}`,
	)
	backup := rule(domain.MeasureSilence, domain.OverNumber, 60)
	backup.Where = "job=backup"
	never := backup
	never.Where = "job=never"

	got := f.measure(t, file, backup, never, rule(domain.MeasureSilence, domain.UnderNumber, 60))

	require.Equal(t, []domain.RuleReading{known(120, true), {Holds: true}, known(1, true)}, got.Rules)
}

func TestMeasure_SilenceOfUnfilteredLinesWithoutATimeCountsFromTheLastWrite(t *testing.T) {
	f := newFixture(t)
	file := f.write(t, `{"ok":true}`)
	require.NoError(t, os.Chtimes(file, time.Time{}, now.Add(-90*time.Second)))

	got := f.measure(t, file, rule(domain.MeasureSilence, domain.OverNumber, 60))

	require.Equal(t, []domain.RuleReading{known(90, true)}, got.Rules)
}

func TestMeasure_AMissingOrEmptyFileHasNoLinesAndStaysMissing(t *testing.T) {
	f := newFixture(t)
	missing := filepath.Join(f.signals, "gone", "errors.jsonl")
	empty := filepath.Join(f.signals, "empty.jsonl")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	for _, file := range []string{missing, empty} {
		got := f.measure(t, file,
			count("", time.Minute), over(domain.MeasureSum, "n", ""),
			rule(domain.MeasureSilence, domain.AtLeastNumber, 60), rule(domain.MeasureSilence, domain.UnderNumber, 60),
		)

		require.Equal(t, domain.ScheduleReading{Rules: []domain.RuleReading{known(0, false), {}, {Holds: true}, {}}}, got, file)
	}
	_, err := os.Stat(filepath.Dir(missing))
	require.True(t, os.IsNotExist(err))
}

func TestMeasure_SamplesAreTheNewestMatchingLinesCut(t *testing.T) {
	f := newFixture(t)
	long := `{"level":"error","m":"` + strings.Repeat("é", 400) + `"}`
	lines := []string{}
	for i := range 6 {
		lines = append(lines, fmt.Sprintf(`{"level":"error","n":%d}`, i))
	}
	lines = append(lines, `{"level":"info"}`, long, `{"level":"warn"}`)
	file := f.write(t, lines...)

	got := f.measure(t, file, count("level=error", 0), count("level=warn", 0))

	require.Equal(t, []string{lines[3], lines[4], lines[5], string([]rune(long)[:300]), lines[8]}, got.Samples)
}

func TestMeasure_ReadsOnlyTheLastFiveMegabytesFromALineStart(t *testing.T) {
	f := newFixture(t)
	file := filepath.Join(f.signals, "big.jsonl")
	huge, err := os.Create(file)
	require.NoError(t, err)
	require.NoError(t, huge.Truncate(2<<30))
	_, err = huge.WriteAt([]byte("\n{\"n\":1}\n{\"n\":2}\n"), 2<<30)
	require.NoError(t, err)
	require.NoError(t, huge.Close())

	got := f.measure(t, file, over(domain.MeasureSum, "n", ""))

	require.Equal(t, []domain.RuleReading{known(3, true)}, got.Rules)
	require.Equal(t, 2, got.Lines)
	require.Zero(t, got.Skipped)

	line := `{"n":1,"pad":"` + strings.Repeat("x", 1000) + `"}`
	f.write(t, strings.Repeat(line+"\n", 6000)+line)
	got = f.measure(t, filepath.Join(f.signals, "errors.jsonl"), count("", 0))

	require.Equal(t, 5<<20/(len(line)+1), got.Lines)
	require.Zero(t, got.Skipped)
}

func TestMeasure_KeepsALineThatStartsExactlyAtTheCut(t *testing.T) {
	f := newFixture(t)
	line := `{"pad":"` + strings.Repeat("x", 1<<20-11) + `"}`
	require.Len(t, line+"\n", 1<<20)
	file := f.write(t, strings.Repeat(line+"\n", 5)+line)

	require.Equal(t, 5, f.measure(t, file, count("", 0)).Lines)
}

func TestMeasure_LeavesTheOriginalAsItWas(t *testing.T) {
	f := newFixture(t)
	file := f.write(t, `{"n":1}`, `broken`)
	past := now.Add(-time.Hour)
	require.NoError(t, os.Chtimes(file, past, past))
	require.NoError(t, os.Chmod(file, 0o400))
	before, err := os.Stat(file)
	require.NoError(t, err)

	f.measure(t, file, count("n=1", 0))

	after, err := os.Stat(file)
	require.NoError(t, err)
	require.Equal(t, before.Size(), after.Size())
	require.Equal(t, before.ModTime(), after.ModTime())
	require.Equal(t, before.Mode(), after.Mode())
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "{\"n\":1}\nbroken\n", string(content))
}

func TestMeasure_FollowsALinkToAFile(t *testing.T) {
	f := newFixture(t)
	file := f.write(t, `{"n":1}`)
	link := filepath.Join(f.signals, "link.jsonl")
	require.NoError(t, os.Symlink(file, link))

	require.Equal(t, 1, f.measure(t, link, count("", 0)).Lines)
}

func TestMeasure_RefusesAFolderAnUnreadableFileAndABadQueryInOneSentence(t *testing.T) {
	f := newFixture(t)
	folder := filepath.Join(f.signals, "folder.jsonl")
	require.NoError(t, os.Mkdir(folder, 0o700))
	linked := filepath.Join(f.signals, "linked.jsonl")
	require.NoError(t, os.Symlink(folder, linked))
	locked := f.write(t, `{}`)
	require.NoError(t, os.Chmod(locked, 0))
	open := filepath.Join(f.signals, "open.jsonl")
	require.NoError(t, os.WriteFile(open, []byte("{}\n"), 0o600))
	for name, tt := range map[string]struct{ file, where, want string }{
		"folder":            {folder, "", "path: folder.jsonl is not a file"},
		"link to a folder":  {linked, "", "path: linked.jsonl is not a file"},
		"unreadable":        {locked, "", "path: errors.jsonl cannot be read: permission denied"},
		"open paren":        {open, "(level=error", "rules[0].where: is not a query: expected ')'"},
		"open quote":        {open, `level="err`, "rules[0].where: is not a query: a quote is not closed"},
		"bad pattern":       {open, "level=~[", "rules[0].where: is not a query: "},
		"no value":          {open + "x", "level=", "rules[0].where: is not a query: "},
		"quote and a slash": {open, `a="b\`, "rules[0].where: is not a query: a quote is not closed"},
	} {
		_, err := f.reader.Measure(t.Context(), tt.file, []domain.ScheduleRule{count(tt.where, 0)}, now)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, tt.want, name)
		require.NotContains(t, err.Error(), "\n", name)
	}
}

func TestPrepare_WritesTheReadmeOnceAndRemovesLeftoverCopies(t *testing.T) {
	f := newFixture(t)
	readme := filepath.Join(f.signals, "README.md")
	written, err := os.ReadFile(readme)
	require.NoError(t, err)
	for _, want := range []string{">> errors.jsonl", `{"time":"%s",`, "`time` on every line", "RFC 3339", ": > errors.jsonl"} {
		require.Contains(t, string(written), want)
	}
	require.NoError(t, os.WriteFile(readme, []byte("mine"), 0o600))
	require.NoError(t, os.MkdirAll(f.copies, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.copies, "left.jsonl"), []byte("{}"), 0o600))

	require.NoError(t, f.reader.Prepare())

	kept, err := os.ReadFile(readme)
	require.NoError(t, err)
	require.Equal(t, "mine", string(kept))
	require.NoDirExists(t, f.copies)
}
