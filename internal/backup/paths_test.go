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
	photoID := "12345678901234567"
	tests := []struct {
		name string
		dest string
		want string
	}{
		{
			name: "absolute destination",
			dest: string(filepath.Separator) + "backup",
			want: filepath.Join(string(filepath.Separator)+"backup", "2c", "97", photoID, photoID+".jpg"),
		},
		{
			name: "current directory destination",
			dest: ".",
			want: filepath.Join("2c", "97", photoID, photoID+".jpg"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IDDirsPath(tt.dest, photoID, "jpg"); got != tt.want {
				t.Errorf("IDDirsPath() = %q, want %q", got, tt.want)
			}
		})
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
