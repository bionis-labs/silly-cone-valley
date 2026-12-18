package pairnet

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	Version       = 1
	MaxFrameBytes = 4096

	typeHello   = "hello"
	typeOffer   = "offer"
	typeReveal  = "reveal"
	typeConfirm = "confirm"
	typeResult  = "result"
	typeBusy    = "busy"

	commitBytes = 32
)

const (
	ResultAdded    = "added"
	ResultAlready  = "already"
	ResultDeclined = "declined"
	ResultFailed   = "failed"
	ResultExpired  = "expired"
)

var resultStatuses = []string{ResultAdded, ResultAlready, ResultDeclined, ResultFailed, ResultExpired}

var ErrBadFrame = errors.New("pairnet: not a pairing frame")

type Frame interface{ frameType() string }

type Hello struct{ Commit []byte }

type Offer struct{ domain.PairOffer }

type Reveal struct {
	Key        string
	PhoneNonce []byte
}

type Confirm struct{ Match bool }

type Result struct{ Status string }

type Busy struct{}

func (Hello) frameType() string   { return typeHello }
func (Offer) frameType() string   { return typeOffer }
func (Reveal) frameType() string  { return typeReveal }
func (Confirm) frameType() string { return typeConfirm }
func (Result) frameType() string  { return typeResult }
func (Busy) frameType() string    { return typeBusy }

type helloWire struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Commit []byte `json:"commit"`
}

type offerWire struct {
	V        int      `json:"v"`
	Type     string   `json:"type"`
	MacNonce []byte   `json:"macNonce"`
	HostKeys []string `json:"hostKeys"`
	User     string   `json:"user"`
	Seconds  int      `json:"seconds"`
}

type revealWire struct {
	V          int    `json:"v"`
	Type       string `json:"type"`
	Key        string `json:"key"`
	PhoneNonce []byte `json:"phoneNonce"`
}

type confirmWire struct {
	V     int    `json:"v"`
	Type  string `json:"type"`
	Match *bool  `json:"match"`
}

type resultWire struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

type busyWire struct {
	V    int    `json:"v"`
	Type string `json:"type"`
}

func WriteFrame(w io.Writer, f Frame) error {
	var wire any
	switch f := f.(type) {
	case Hello:
		wire = helloWire{V: Version, Type: typeHello, Commit: f.Commit}
	case Offer:
		wire = offerWire{V: Version, Type: typeOffer, MacNonce: f.MacNonce, HostKeys: f.HostKeys, User: f.User, Seconds: f.Seconds}
	case Reveal:
		wire = revealWire{V: Version, Type: typeReveal, Key: f.Key, PhoneNonce: f.PhoneNonce}
	case Confirm:
		wire = confirmWire{V: Version, Type: typeConfirm, Match: &f.Match}
	case Result:
		wire = resultWire{V: Version, Type: typeResult, Status: f.Status}
	case Busy:
		wire = busyWire{V: Version, Type: typeBusy}
	default:
		return fmt.Errorf("%w: %T", ErrBadFrame, f)
	}
	line, err := json.Marshal(wire)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if len(line) > MaxFrameBytes {
		return fmt.Errorf("%w: a frame of %d bytes is over the %d byte limit", ErrBadFrame, len(line), MaxFrameBytes)
	}
	_, err = w.Write(line)
	return err
}

func ReadFrame(r *bufio.Reader, limit int) (Frame, error) {
	line, err := readLine(r, limit)
	if err != nil {
		return nil, err
	}
	var head struct {
		V    int    `json:"v"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadFrame, err)
	}
	if head.V != Version {
		return nil, fmt.Errorf("%w: version %d", ErrBadFrame, head.V)
	}
	switch head.Type {
	case typeHello:
		return decode(line, func(w helloWire) (Frame, error) {
			if len(w.Commit) != commitBytes {
				return nil, fmt.Errorf("%w: a commit of %d bytes", ErrBadFrame, len(w.Commit))
			}
			return Hello{Commit: w.Commit}, nil
		})
	case typeOffer:
		return decode(line, func(w offerWire) (Frame, error) {
			return Offer{PairOffer: domain.PairOffer{MacNonce: w.MacNonce, HostKeys: w.HostKeys, User: w.User, Seconds: w.Seconds}}, nil
		})
	case typeReveal:
		return decode(line, func(w revealWire) (Frame, error) {
			if w.Key == "" || len(w.PhoneNonce) != domain.PairNonceBytes {
				return nil, fmt.Errorf("%w: an empty key or a nonce of %d bytes", ErrBadFrame, len(w.PhoneNonce))
			}
			return Reveal{Key: w.Key, PhoneNonce: w.PhoneNonce}, nil
		})
	case typeConfirm:
		return decode(line, func(w confirmWire) (Frame, error) {
			if w.Match == nil {
				return nil, fmt.Errorf("%w: no match", ErrBadFrame)
			}
			return Confirm{Match: *w.Match}, nil
		})
	case typeResult:
		return decode(line, func(w resultWire) (Frame, error) {
			if !slices.Contains(resultStatuses, w.Status) {
				return nil, fmt.Errorf("%w: status %q", ErrBadFrame, w.Status)
			}
			return Result{Status: w.Status}, nil
		})
	case typeBusy:
		return decode(line, func(busyWire) (Frame, error) { return Busy{}, nil })
	}
	return nil, fmt.Errorf("%w: type %q", ErrBadFrame, head.Type)
}

func decode[W any](line []byte, build func(W) (Frame, error)) (Frame, error) {
	var wire W
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadFrame, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: more than one value on a line", ErrBadFrame)
	}
	return build(wire)
}

func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if b == '\n' {
			return line, nil
		}
		line = append(line, b)
		if len(line)+1 > limit {
			return nil, fmt.Errorf("%w: a line over %d bytes", ErrBadFrame, limit)
		}
	}
}
