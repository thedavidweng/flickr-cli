package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/thedavidweng/flickr-cli/internal/model"
)

type compactJSONTree struct{}

func (compactJSONTree) MarshalJSON() ([]byte, error) {
	return []byte(`{"drop":"","keep":"custom","nested":{"drop":""},"items":[{"drop":""}]}`), nil
}

type compactText string

func (t compactText) MarshalText() ([]byte, error) {
	return []byte(t), nil
}

func TestCompactPruningMatchesLegacySemantics(t *testing.T) {
	type nested struct {
		Empty string `json:"empty"`
		Keep  string `json:"keep"`
	}
	type fixture struct {
		Name   string           `json:"name"`
		Empty  string           `json:"empty"`
		Omit   string           `json:"omit,omitempty"`
		Zero   int              `json:"zero"`
		False  bool             `json:"false"`
		Nested nested           `json:"nested"`
		Items  []map[string]any `json:"items"`
	}
	type embeddedFixture struct {
		nested
		Name string `json:"name"`
	}

	inputs := []any{
		map[string]any{
			"empty":      "",
			"null":       nil,
			"emptySlice": []any{},
			"emptyMap":   map[string]any{},
			"zero":       0,
			"false":      false,
			"nested": map[string]any{
				"drop": "",
				"keep": "value",
				"inner": map[string]any{
					"drop": "",
				},
			},
			"items": []any{
				map[string]any{"id": "p1", "empty": "", "nested": map[string]any{"drop": ""}},
			},
		},
		fixture{
			Name:   "fixture",
			Zero:   0,
			False:  false,
			Nested: nested{Empty: "", Keep: "kept"},
			Items: []map[string]any{
				{"id": "p1", "empty": ""},
			},
		},
		embeddedFixture{
			nested: nested{Empty: "", Keep: "embedded"},
			Name:   "outer",
		},
		model.Envelope{
			OK: true,
			Data: map[string]any{
				"items": []any{map[string]any{"id": "p1", "empty": ""}},
				"empty": "",
			},
			Error: &model.ErrorBody{Code: "CODE", Message: "message", Retryable: false},
			Meta: model.Meta{
				Command:       "photos.list",
				SchemaVersion: model.SchemaVersion,
			},
		},
		map[string]any{
			"custom":    compactJSONTree{},
			"emptyText": compactText(""),
			"text":      compactText("kept"),
		},
	}

	for i, input := range inputs {
		legacy, err := legacyMarshalCompact(input)
		if err != nil {
			t.Fatalf("legacy marshal %d: %v", i, err)
		}
		direct, err := json.Marshal(pruneCompact(reflect.ValueOf(input)))
		if err != nil {
			t.Fatalf("direct marshal %d: %v", i, err)
		}
		if !bytes.Equal(direct, legacy) {
			t.Errorf("case %d mismatch\ndirect: %s\nlegacy: %s", i, direct, legacy)
		}
	}
}

func legacyMarshalCompact(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return b, nil
	}
	legacyCleanMap(raw)
	return json.Marshal(raw)
}

func legacyCleanMap(m map[string]any) {
	for k, val := range m {
		switch v := val.(type) {
		case nil:
			delete(m, k)
		case string:
			if v == "" {
				delete(m, k)
			}
		case []any:
			if len(v) == 0 {
				delete(m, k)
			}
		case map[string]any:
			legacyCleanMap(v)
			if len(v) == 0 {
				delete(m, k)
			}
		}
	}
}

func BenchmarkRendererWriteJSON(b *testing.B) {
	photos := make([]map[string]any, 200)
	for i := range photos {
		photos[i] = map[string]any{
			"id":          fmt.Sprintf("photo-%03d", i),
			"title":       fmt.Sprintf("Benchmark photo %03d", i),
			"owner":       "benchmark-user",
			"description": "",
			"tags":        []string{"benchmark", "photo"},
			"sizes": []map[string]any{
				{"label": "Original", "width": 4000, "height": 3000, "source": "https://example.com/original.jpg"},
				{"label": "Large", "width": 1024, "height": 768, "source": "https://example.com/large.jpg"},
			},
			"metadata": map[string]any{
				"camera": "",
				"lens":   "50mm",
			},
		}
	}
	data := map[string]any{
		"items": photos,
		"pagination": map[string]any{
			"page":     1,
			"pages":    1,
			"per_page": 200,
			"total":    200,
		},
	}
	meta := RuntimeMetaInput{
		Command:   "photos.list",
		Profile:   "default",
		RequestID: "benchmark-request",
		StartedAt: time.Now(),
	}

	for _, tc := range []struct {
		name    string
		compact bool
	}{
		{name: "standard"},
		{name: "compact", compact: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			r := &Renderer{Out: io.Discard, Err: io.Discard, JSON: true, Compact: tc.compact}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.writeJSON(meta, data, nil, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
