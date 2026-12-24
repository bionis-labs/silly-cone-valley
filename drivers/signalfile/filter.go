package signalfile

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"regexp/syntax"
	"strings"

	"github.com/xZhad/jsonldb"
)

const maxPatternInstructions = 200

var operators = []string{"!=", ">=", "<=", "~=", "^=", "$=", "=~", "=", ">", "<"}

type clause struct {
	text  string
	opens bool
}

var colonPair = regexp.MustCompile(`"(?:\\.|[^"\\])*"|(^|[\s(!]|\|=)([\pL_][\pL\pN_-]*(?:\.[\pL\pN_-]+)*):[ \t]*([!<>~^$]=|=~|[=<>])?`)

func matching(collection *jsonldb.Collection, where string) ([]jsonldb.Doc, error) {
	where = withoutColons(where)
	if err := checkFilter(where); err != nil {
		return nil, err
	}
	result, err := collection.Query(where)
	if err != nil {
		return nil, err
	}
	return result.Docs(), nil
}

func checkFilter(where string) error {
	clauses, err := clausesOf(where)
	if err != nil {
		return err
	}
	instructions := 0
	for _, c := range clauses {
		if strings.EqualFold(c.text, "and") || strings.EqualFold(c.text, "or") {
			return errors.New("a space means and, and |= means or; remove the word or put it in quotes")
		}
		operator, value := operationOf(c.text)
		if operator != "=~" {
			continue
		}
		pattern, quoted := unquote(value)
		if !quoted && c.opens {
			return errors.New("put a pattern with a parenthesis in quotes")
		}
		size, err := instructionsOf(pattern)
		if err != nil {
			return err
		}
		if instructions += size; instructions > maxPatternInstructions {
			return errors.New("the pattern costs too much to run; make its repeats shorter")
		}
	}
	return nil
}

func withoutColons(where string) string {
	return colonPair.ReplaceAllStringFunc(where, func(found string) string {
		parts := colonPair.FindStringSubmatch(found)
		if parts[2] == "" {
			return found
		}
		return parts[1] + parts[2] + cmp.Or(parts[3], "=")
	})
}

func clausesOf(where string) ([]clause, error) {
	var clauses []clause
	for i := 0; i < len(where); {
		switch {
		case strings.IndexByte(" \t()!", where[i]) >= 0:
			i++
		case strings.HasPrefix(where[i:], "|="):
			i += 2
		default:
			end, err := clauseEnd(where, i)
			if err != nil {
				return nil, err
			}
			clauses = append(clauses, clause{text: strings.TrimSpace(where[i:end]), opens: end < len(where) && where[end] == '('})
			i = end
		}
	}
	return clauses, nil
}

func clauseEnd(where string, i int) (int, error) {
	for i < len(where) && strings.IndexByte(" \t()", where[i]) < 0 && !strings.HasPrefix(where[i:], "|=") {
		if where[i] == '"' {
			end := quoteEnd(where, i)
			if end < 0 {
				return 0, errors.New("a quote is not closed")
			}
			i = end
			continue
		}
		i++
	}
	return i, nil
}

func quoteEnd(text string, start int) int {
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return -1
}

func operationOf(text string) (operator, value string) {
	for _, operator := range operators {
		for i := 0; i < len(text); i++ {
			if text[i] == '"' {
				end := quoteEnd(text, i)
				if end < 0 {
					break
				}
				i = end - 1
			} else if strings.HasPrefix(text[i:], operator) {
				return operator, strings.TrimSpace(text[i+len(operator):])
			}
		}
	}
	return "", ""
}

func unquote(value string) (string, bool) {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return value, false
	}
	var text string
	if json.Unmarshal([]byte(value), &text) != nil {
		text = value[1 : len(value)-1]
	}
	return text, true
}

func instructionsOf(pattern string) (int, error) {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return 0, err
	}
	program, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return 0, err
	}
	return len(program.Inst), nil
}
