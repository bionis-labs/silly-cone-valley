package domain

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxPhoneComment   = 80
	phoneKeyType      = "ecdsa-sha2-nistp256"
	phoneKeyCurve     = "nistp256"
	phonePointLength  = 65
	phoneUncompressed = 0x04
	phoneLengthPrefix = 4
	phoneMaxPort      = 65535
)

type PhoneKey struct {
	blob    string
	comment string
}

func ParsePhoneKey(line string) (PhoneKey, error) {
	if reason := phoneLineFault(line); reason != "" {
		return PhoneKey{}, invalid("key", reason)
	}
	keyType, rest, _ := strings.Cut(line, " ")
	if keyType != phoneKeyType {
		return PhoneKey{}, invalid("key", "must be an "+phoneKeyType+" key")
	}
	blob, comment, hasComment := strings.Cut(rest, " ")
	if reason := phoneBlobFault(blob); reason != "" {
		return PhoneKey{}, invalid("key", reason)
	}
	if reason := phoneCommentFault(comment, hasComment); reason != "" {
		return PhoneKey{}, invalid("comment", reason)
	}
	return PhoneKey{blob: blob, comment: comment}, nil
}

func (k PhoneKey) Type() string { return phoneKeyType }

func (k PhoneKey) Blob() string { return k.blob }

func (k PhoneKey) Comment() string { return k.comment }

func AuthorizedLine(key PhoneKey, port int, command string) (string, error) {
	switch {
	case key.blob == "":
		return "", invalid("key", "is empty")
	case port < 1 || port > phoneMaxPort:
		return "", invalid("port", "must be from 1 to "+strconv.Itoa(phoneMaxPort))
	case !strings.HasPrefix(command, "/"):
		return "", invalid("command", "must be an absolute path")
	case strings.ContainsFunc(command, phoneCommandRuneRefused):
		return "", invalid("command", "has a quote, a backslash or a hidden character")
	}
	var b strings.Builder
	b.WriteString(`restrict,port-forwarding,permitopen="127.0.0.1:` + strconv.Itoa(port) + `",command="` + command + `" ` + phoneKeyType + " " + key.blob)
	if key.comment != "" {
		b.WriteString(" " + key.comment)
	}
	b.WriteString("\n")
	return b.String(), nil
}

func phoneCommandRuneRefused(r rune) bool {
	return r == '"' || r == '\\' || hiddenRune(r)
}

func phoneLineFault(line string) string {
	switch {
	case line == "":
		return "is empty"
	case !utf8.ValidString(line):
		return "is not valid text"
	case strings.ContainsFunc(line, unicode.IsControl):
		return "has a control character"
	}
	return ""
}

func phoneBlobFault(blob string) string {
	raw, err := base64.StdEncoding.Strict().DecodeString(blob)
	if err != nil {
		return "is not base64"
	}
	fields, ok := phoneWireFields(raw)
	if !ok || len(fields) != 3 || string(fields[0]) != phoneKeyType || string(fields[1]) != phoneKeyCurve {
		return "is not an " + phoneKeyType + " public key"
	}
	point := fields[2]
	if len(point) != phonePointLength || point[0] != phoneUncompressed {
		return "does not hold an uncompressed P-256 point"
	}
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return "holds a point that is not on the P-256 curve"
	}
	return ""
}

func phoneWireFields(raw []byte) ([][]byte, bool) {
	var fields [][]byte
	for len(raw) > 0 {
		if len(raw) < phoneLengthPrefix {
			return nil, false
		}
		size := binary.BigEndian.Uint32(raw)
		raw = raw[phoneLengthPrefix:]
		if uint64(size) > uint64(len(raw)) {
			return nil, false
		}
		fields = append(fields, raw[:size])
		raw = raw[size:]
	}
	return fields, true
}

func phoneCommentFault(comment string, present bool) string {
	switch {
	case present && comment == "", strings.HasPrefix(comment, " "), strings.HasSuffix(comment, " "), strings.Contains(comment, "  "):
		return "has a leading, trailing or doubled space"
	case strings.ContainsFunc(comment, hiddenRune):
		return "has a hidden character"
	case strings.Contains(comment, `"`):
		return "has a double quote"
	case utf8.RuneCountInString(comment) > MaxPhoneComment:
		return "is longer than " + strconv.Itoa(MaxPhoneComment) + " characters"
	}
	return ""
}
