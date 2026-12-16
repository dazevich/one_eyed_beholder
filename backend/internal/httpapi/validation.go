package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// strictPositiveInt accepts only exact JSON integer literals >= 1 (rejects floats like 1.5 or 1.0, strings, nulls, booleans, <= 0).
type strictPositiveInt struct {
	Value int
}

func (s *strictPositiveInt) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("integer value is required")
	}
	// Must be digits only (no '-', no '.', no 'e'/'E', no quotes).
	for _, b := range trimmed {
		if b < '0' || b > '9' {
			return errors.New("must be a positive integer")
		}
	}
	v, err := strconv.ParseInt(string(trimmed), 10, 64)
	if err != nil || v < 1 || v > math.MaxInt32 {
		return errors.New("integer out of range")
	}
	s.Value = int(v)
	return nil
}

// strictNonEmptyString accepts only non-null, non-empty JSON strings.
type strictNonEmptyString struct {
	Value string
}

func (s *strictNonEmptyString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if !utf8.Valid(trimmed) || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("valid UTF-8 string is required")
	}
	var val string
	if err := json.Unmarshal(trimmed, &val); err != nil {
		return err
	}
	if !validID(val) {
		return errors.New("invalid string")
	}
	s.Value = val
	return nil
}

func validID(val string) bool {
	return utf8.ValidString(val) && strings.TrimSpace(val) != "" && !strings.ContainsRune(val, 0)
}

const maxKeyBytes = 128

// Consume each required field exactly once. Struct decoding would also accept
// case-insensitive matches and silently overwrite duplicate fields.
func decodeStrictJSON(w http.ResponseWriter, r *http.Request, fields map[string]any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New("expected object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		name, ok := tok.(string)
		if !ok || fields[name] == nil {
			return errors.New("unknown or duplicate field")
		}
		if err := dec.Decode(fields[name]); err != nil {
			return err
		}
		delete(fields, name)
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return errors.New("missing field")
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}
