package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strconv"
)

const (
	RecordsReadTool = GatewayToolPrefix + "records_read"
	RecordPageRunes = 4000
)

type TaskInput struct {
	Task   TaskID
	Record RecordID
	Title  string
}

func (t Task) Inputs(board []Task) []TaskInput {
	var inputs []TaskInput
	for _, id := range t.deps {
		i := slices.IndexFunc(board, func(b Task) bool { return b.id == id })
		if i < 0 {
			continue
		}
		dep := board[i]
		if dep.goal != t.goal || dep.Kind() != KindResearch || dep.state != TaskStateDone {
			continue
		}
		inputs = append(inputs, TaskInput{Task: dep.id, Record: dep.record, Title: dep.contract.title.String()})
	}
	return inputs
}

func FindInput(inputs []TaskInput, id string) (TaskInput, bool) {
	i := slices.IndexFunc(inputs, func(in TaskInput) bool { return in.Record.String() == id })
	if i < 0 {
		return TaskInput{}, false
	}
	return inputs[i], true
}

func InputRecords(inputs []TaskInput) []RecordID {
	records := make([]RecordID, len(inputs))
	for i, in := range inputs {
		records[i] = in.Record
	}
	return records
}

type TextPage struct {
	Text  string
	From  int
	To    int
	Total int
}

func (p TextPage) Last() bool { return p.To >= p.Total }

func PageOfRecord(body string, offset int) (TextPage, error) {
	return pageOf(body, offset, RecordPageRunes, "record")
}

func pageOf(text string, offset, size int, whole string) (TextPage, error) {
	runes := []rune(text)
	total := len(runes)
	if offset < 0 || offset > 0 && offset >= total {
		return TextPage{}, invalid("offset", "must be 0 or more and less than the "+strconv.Itoa(total)+" characters of the "+whole)
	}
	to := min(offset+size, total)
	return TextPage{Text: string(runes[offset:to]), From: offset, To: to, Total: total}, nil
}

type RecordRead struct {
	Record RecordID
	Offset int
}

func RecordReads(events []Event) []RecordRead {
	asked := map[string]RecordRead{}
	var reads []RecordRead
	for _, e := range events {
		switch ev := e.(type) {
		case ToolRequested:
			if read, ok := recordRead(ev); ok {
				asked[ev.ToolUseID] = read
			}
		case ToolCompleted:
			if read, ok := asked[ev.ToolUseID]; ok && !ev.IsError {
				reads = append(reads, read)
			}
		}
	}
	return reads
}

func recordRead(ev ToolRequested) (RecordRead, bool) {
	if ev.Tool != RecordsReadTool || ev.Verdict != VerdictAllow && ev.Verdict != VerdictLeftToRuntime {
		return RecordRead{}, false
	}
	input, err := ParseRecordsReadInput([]byte(ev.Input))
	if err != nil {
		return RecordRead{}, false
	}
	id, err := ParseRecordID(input.ID)
	if err != nil {
		return RecordRead{}, false
	}
	return RecordRead{Record: id, Offset: input.Offset}, true
}

type RecordsReadInput struct {
	ID     string
	Offset int
}

func ParseRecordsReadInput(raw []byte) (RecordsReadInput, error) {
	id, offset, err := textAndOffset(raw, "id", "an id")
	return RecordsReadInput{ID: id, Offset: offset}, err
}

func textAndOffset(raw []byte, name, described string) (string, int, error) {
	var members map[string]jsontext.Value
	if err := json.Unmarshal(raw, &members); err != nil || members == nil {
		return "", 0, invalid("arguments", "must be a JSON object with "+described+" and an optional offset")
	}
	for member := range members {
		if member != name && member != "offset" {
			return "", 0, invalid("arguments", "may hold only "+name+" and offset, got "+strconv.QuoteToASCII(ClipRunes(member, maxEchoedLine)))
		}
	}
	var text string
	value, present := members[name]
	if !present || value.Kind() != '"' || json.Unmarshal(value, &text) != nil {
		return "", 0, invalid(name, "must be text")
	}
	offset := 0
	if raw, present := members["offset"]; present {
		n, err := plainInteger(raw)
		if err != nil {
			return "", 0, err
		}
		offset = n
	}
	return text, offset, nil
}

func plainInteger(v jsontext.Value) (int, error) {
	n, err := strconv.ParseUint(string(v), 10, 31)
	if err != nil {
		return 0, invalid("offset", "must be a whole number written in digits, such as 0 or 4000")
	}
	return int(n), nil
}

func ReadInFull(length int, reads []RecordRead, record RecordID) bool {
	var offsets []int
	for _, r := range reads {
		if r.Record == record {
			offsets = append(offsets, r.Offset)
		}
	}
	if length == 0 {
		return slices.Contains(offsets, 0)
	}
	reach := 0
	for reach < length {
		next := reach
		for _, o := range offsets {
			if o <= reach {
				next = max(next, min(o+RecordPageRunes, length))
			}
		}
		if next == reach {
			return false
		}
		reach = next
	}
	return true
}
