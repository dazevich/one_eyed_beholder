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
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// strictPositiveInt accepts only exact JSON integer literals >= 1 (rejects floats like 1.5 or 1.0, strings, nulls, booleans, <= 0).
type strictPositiveInt struct {
	Value int
	Set   bool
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
	s.Set = true
	return nil
}

// strictNonEmptyString accepts only non-null, non-empty JSON strings.
type strictNonEmptyString struct {
	Value string
	Set   bool
}

func (s *strictNonEmptyString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return errors.New("string value is required")
	}
	var val string
	if err := json.Unmarshal(trimmed, &val); err != nil {
		return err
	}
	if strings.TrimSpace(val) == "" {
		return errors.New("string must not be empty")
	}
	s.Value = val
	s.Set = true
	return nil
}

// decodeStrictJSON decodes a single JSON object rejecting unknown fields and trailing data.
func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Ensure there is no trailing data after the first JSON value.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing data in JSON body")
	}
	return nil
}
