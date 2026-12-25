package backup

import (
	"path/filepath"
	"testing"
)

func TestSafeName(t *testing.T) {
	tests := []struct {
		input    string
		fallback string
		expected string
	}{
		{"hello", "unnamed", "hello"},
		{"hello/world", "unnamed", "hello_world"},
		{"hello\\world", "unnamed", "hello_world"},
		{"hello\x00world", "unnamed", "hello_world"},
		{"", "fallback", "fallback"},
		{"  ", "fallback", "fallback"},
		{"...", "fallback", "fallback"},
		{"CON", "unnamed", "CON_"},
		{"PRN", "unnamed", "PRN_"},
		{"normal-file", "unnamed", "normal-file"},
		{"con", "unnamed", "con_"},
		{"lpt9", "unnamed", "lpt9_"},
		{"  trimmed  ", "unnamed", "trimmed"},
		{"trailing...  ", "unnamed", "trailing"},
		{"My Vacation Photos 2026", "unnamed", "My Vacation Photos 2026"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := SafeName(tt.input, tt.fallback)
			if got != tt.expected {
				t.Errorf("SafeName(%q, %q) = %q, want %q", tt.input, tt.fallback, got, tt.expected)
			}
		})
	}
}

func TestIDDirsPath(t *testing.T) {
	dest := string(filepath.Separator) + "backup"
	got := IDDirsPath(dest, "12345678901234567", "jpg")
	want := filepath.Join(dest, "2c", "97", "12345678901234567", "12345678901234567.jpg")
	if got != want {
		t.Errorf("IDDirsPath() = %q, want %q", got, want)
	}
}

func BenchmarkSafeName(b *testing.B) {
	for b.Loop() {
		_ = SafeName("My Vacation Photos 2026 Castle Gardens", "unnamed")
	}
}

func BenchmarkIDDirsPath(b *testing.B) {
	for b.Loop() {
		_ = IDDirsPath("/backup", "12345678901234567", "jpg")
	}
}
