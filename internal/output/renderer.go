package output

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thedavidweng/flickr-cli/internal/model"
)

// RuntimeMetaInput provides the data needed to populate envelope Meta.
// This mirrors model.RuntimeMetaInput but avoids import cycle with cli.
type RuntimeMetaInput struct {
	Command   string
	Profile   string
	RequestID string
	StartedAt time.Time
}

// Renderer handles all output: human-readable and JSON envelope.
type Renderer struct {
	Out     io.Writer
	Err     io.Writer
	JSON    bool
	Pretty  bool
	Compact bool
	Full    bool
	Quiet   bool
	NoColor bool
	Verbose bool
}

// Success writes a successful envelope or human-readable output.
func (r *Renderer) Success(metaInput RuntimeMetaInput, data any, warnings []string) error {
	if r.JSON {
		return r.writeJSON(metaInput, data, warnings, nil)
	}
	return nil
}

// Failure writes an error envelope or human-readable error and returns a
// CommandError so Cobra propagates the correct exit code.
func (r *Renderer) Failure(metaInput RuntimeMetaInput, errBody model.ErrorBody) error {
	if r.JSON {
		_ = r.writeJSON(metaInput, nil, nil, &errBody)
	} else {
		_, _ = fmt.Fprintf(r.Err, "error: %s\n", errBody.Message)
	}
	return &model.CommandError{Code: errBody.Code, Message: errBody.Message}
}

// Human writes human-readable output to stdout.
// When Quiet is true, output is suppressed.
func (r *Renderer) Human(format string, args ...any) {
	if r.Quiet {
		return
	}
	_, _ = fmt.Fprintf(r.Out, format, args...)
}

// Diagnostics writes verbose diagnostic information to stderr.
func (r *Renderer) Diagnostics(format string, args ...any) {
	if r.Verbose {
		_, _ = fmt.Fprintf(r.Err, "[debug] "+format+"\n", args...)
	}
}

var jsonBufferPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

func (r *Renderer) writeJSON(metaInput RuntimeMetaInput, data any, warnings []string, errBody *model.ErrorBody) error {
	env := model.Envelope{
		OK:    errBody == nil,
		Data:  data,
		Error: errBody,
		Meta: model.Meta{
			Command:       metaInput.Command,
			Profile:       metaInput.Profile,
			DurationMS:    time.Since(metaInput.StartedAt).Milliseconds(),
			SchemaVersion: model.SchemaVersion,
			RequestID:     metaInput.RequestID,
			Warnings:      warnings,
		},
	}

	buf, ok := jsonBufferPool.Get().(*bytes.Buffer)
	if !ok {
		buf = new(bytes.Buffer)
	}
	buf.Reset()
	defer jsonBufferPool.Put(buf)

	var value any = env
	encoder := json.NewEncoder(buf)
	switch {
	case r.Pretty:
		encoder.SetIndent("", "  ")
	case r.Compact && !r.Full:
		value = pruneCompact(reflect.ValueOf(env))
	}
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("failed to marshal envelope: %w", err)
	}
	_, err := r.Out.Write(buf.Bytes())
	return err
}

var (
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
)

func pruneCompact(v reflect.Value) any {
	pruned, _ := pruneCompactValue(v)
	return pruned
}

func pruneCompactValue(v reflect.Value) (any, bool) {
	if !v.IsValid() {
		return nil, true
	}
	for v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil, true
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, true
		}
		if v.Type().Implements(jsonMarshalerType) || v.Type().Implements(textMarshalerType) {
			return pruneCompactMarshaler(v)
		}
		return pruneCompactValue(v.Elem())
	}
	if v.Type().Implements(jsonMarshalerType) || v.Type().Implements(textMarshalerType) {
		return pruneCompactMarshaler(v)
	}
	if !v.CanInterface() {
		return nil, true
	}

	switch v.Kind() {
	case reflect.Struct:
		return pruneCompactStruct(v)
	case reflect.Map:
		return pruneCompactMap(v)
	case reflect.Slice, reflect.Array:
		if v.Len() == 0 || (v.Kind() == reflect.Slice && v.IsNil()) {
			return nil, true
		}
		return v.Interface(), false
	case reflect.String:
		return v.Interface(), v.Len() == 0
	default:
		return v.Interface(), false
	}
}

func pruneCompactStruct(v reflect.Value) (map[string]any, bool) {
	out := make(map[string]any, v.NumField())
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" && !field.Anonymous {
			continue
		}
		name, omitEmpty, omitZero, skip := compactJSONField(&field)
		if skip {
			continue
		}
		value := v.Field(i)
		if field.Anonymous && name == "" {
			if mergeCompactEmbedded(out, value) {
				continue
			}
			name = field.Name
		}
		if omitEmpty && emptyJSONValue(value) || omitZero && value.IsZero() {
			continue
		}
		pruned, omit := pruneCompactValue(value)
		if !omit {
			out[name] = pruned
		}
	}
	return out, len(out) == 0
}

func compactJSONField(field *reflect.StructField) (name string, omitEmpty, omitZero, skip bool) {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return "", false, false, true
	}
	name, options, _ := strings.Cut(tag, ",")
	for option := range strings.SplitSeq(options, ",") {
		switch option {
		case "omitempty":
			omitEmpty = true
		case "omitzero":
			omitZero = true
		}
	}
	if name == "" && !field.Anonymous {
		name = field.Name
	}
	return name, omitEmpty, omitZero, false
}

func pruneCompactMarshaler(v reflect.Value) (any, bool) {
	if !v.CanInterface() {
		return nil, true
	}
	if v.Type().Implements(jsonMarshalerType) {
		marshaler, ok := v.Interface().(json.Marshaler)
		if !ok {
			return v.Interface(), false
		}
		raw, err := marshaler.MarshalJSON()
		if err != nil {
			return v.Interface(), false
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return v.Interface(), false
		}
		return pruneCompactValue(reflect.ValueOf(decoded))
	}

	marshaler, ok := v.Interface().(encoding.TextMarshaler)
	if !ok {
		return v.Interface(), false
	}
	text, err := marshaler.MarshalText()
	if err != nil {
		return v.Interface(), false
	}
	return string(text), len(text) == 0
}

func mergeCompactEmbedded(out map[string]any, value reflect.Value) bool {
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return true
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct || value.Type().Implements(jsonMarshalerType) {
		return false
	}
	embedded, _ := pruneCompactStruct(value)
	for key, val := range embedded {
		if _, exists := out[key]; !exists {
			out[key] = val
		}
	}
	return true
}

func emptyJSONValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	default:
		return false
	}
}

func pruneCompactMap(v reflect.Value) (any, bool) {
	if v.IsNil() || v.Len() == 0 {
		return nil, true
	}
	out := make(map[string]any, v.Len())
	iter := v.MapRange()
	for iter.Next() {
		key, ok := compactMapKey(iter.Key())
		if !ok {
			return v.Interface(), false
		}
		pruned, omit := pruneCompactValue(iter.Value())
		if !omit {
			out[key] = pruned
		}
	}
	return out, len(out) == 0
}

func compactMapKey(key reflect.Value) (string, bool) {
	switch key.Kind() {
	case reflect.String:
		return key.String(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(key.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(key.Uint(), 10), true
	}
	if key.CanInterface() {
		if marshaler, ok := key.Interface().(encoding.TextMarshaler); ok {
			text, err := marshaler.MarshalText()
			return string(text), err == nil
		}
	}
	return "", false
}
