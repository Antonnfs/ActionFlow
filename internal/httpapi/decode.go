package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxBodyBytes is the request body limit.
const MaxBodyBytes = 64 << 10

// optionalString distinguishes an omitted JSON field (Set=false) from an
// explicit null (Set=true, Null=true) and a string value.
type optionalString struct {
	Set   bool
	Null  bool
	Value string
}

func (o *optionalString) UnmarshalJSON(b []byte) error {
	// Reset first so the state never mixes values from several calls.
	*o = optionalString{Set: true}
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

// decodeJSONBody strictly decodes a single JSON object into dst.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) *problem {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return newProblem(http.StatusUnsupportedMediaType, "unsupported-media-type",
			"Content-Type must be application/json")
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return newProblem(http.StatusRequestEntityTooLarge, "payload-too-large",
				"request body must not exceed "+strconv.Itoa(MaxBodyBytes)+" bytes")
		}
		return badRequest("could not read request body")
	}
	if !utf8.Valid(body) {
		return badRequest("request body must be valid UTF-8")
	}
	trimmed := bytes.TrimLeft(body, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return badRequest("request body must be a JSON object")
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return badRequest(describeDecodeError(err))
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return badRequest("request body must contain a single JSON object")
	}
	if name, dup := duplicateKey(body); dup {
		return badRequest("duplicate field " + strconv.Quote(name))
	}
	return nil
}

// duplicateKey reports the first repeated top-level key of a JSON object that
// already decoded successfully. encoding/json would silently apply the last
// occurrence (and match names case-insensitively), so a repeated field is
// ambiguous and rejected instead. Keys are compared case-folded to match the
// decoder's field matching.
func duplicateKey(body []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return "", false
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		name, _ := tok.(string)
		folded := foldKey(name)
		if seen[folded] {
			return name, true
		}
		seen[folded] = true
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return "", false
		}
	}
	return "", false
}

// foldKey maps every rune to the smallest member of its Unicode simple case
// folding orbit, so keys that encoding/json treats as equal fold equally.
func foldKey(s string) string {
	return strings.Map(func(r rune) rune {
		lowest := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < lowest {
				lowest = f
			}
		}
		return lowest
	}, s)
}

func describeDecodeError(err error) string {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
	)
	switch {
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return "request body is malformed JSON"
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return "field " + strconv.Quote(typeErr.Field) + " must be a string"
		}
		return "request body contains a value of the wrong type"
	}
	// encoding/json has no typed error for DisallowUnknownFields. Use the
	// field name when the message has the known shape; otherwise fall back to
	// a generic message. The status is 400 either way.
	msg := err.Error()
	if name, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
		return "unknown field " + name
	}
	if strings.Contains(msg, "unknown field") {
		return "request body contains an unknown field"
	}
	return "request body is invalid"
}

// fieldErrors collects 422 field errors while converting DTO strings.
type fieldErrors []problemField

func (fe *fieldErrors) add(field, detail string) {
	*fe = append(*fe, problemField{Pointer: "/" + field, Detail: detail})
}

// parseUUID accepts only the canonical 36-character hyphenated form and
// rejects the nil UUID, which never identifies a real workspace, meeting,
// user or task.
func parseUUID(s string) (uuid.UUID, bool) {
	if len(s) != 36 {
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(s)
	return id, err == nil && id != uuid.Nil
}

func (fe *fieldErrors) uuidField(field string, s *string) *uuid.UUID {
	if s == nil {
		return nil
	}
	id, ok := parseUUID(*s)
	if !ok {
		fe.add(field, "must be a non-nil UUID")
		return nil
	}
	return &id
}

func (fe *fieldErrors) timeField(field string, s *string) *time.Time {
	if s == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, *s)
	if err != nil {
		fe.add(field, "must be an RFC 3339 timestamp")
		return nil
	}
	return &t
}

// ptr converts a set optionalString to a nullable pointer (nil for null).
func (o optionalString) ptr() *string {
	if o.Null {
		return nil
	}
	return &o.Value
}
