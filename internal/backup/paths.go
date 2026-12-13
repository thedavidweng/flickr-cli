package backup

import (
	"crypto/md5"
	"encoding/hex"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

var reservedNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// SafeName sanitizes a string for use as a filename.
func SafeName(input, fallback string) string {
	start := 0
	for start < len(input) {
		r, size := utf8.DecodeRuneInString(input[start:])
		if unsafeNameChar(r) || !unicode.IsSpace(r) {
			break
		}
		start += size
	}

	end := len(input)
	for end > start {
		r, size := utf8.DecodeLastRuneInString(input[:end])
		if unsafeNameChar(r) || !unicode.IsSpace(r) {
			break
		}
		end -= size
	}
	for end > start {
		r, size := utf8.DecodeLastRuneInString(input[:end])
		if r != '.' {
			break
		}
		end -= size
	}

	s := input[start:end]
	if _, reserved := reservedNames[strings.ToUpper(s)]; reserved {
		s += "_"
	}
	if s == "" {
		return fallback
	}

	var result strings.Builder
	result.Grow(len(s))
	for _, r := range s {
		if !unsafeNameChar(r) && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' || r == ' ') {
			result.WriteRune(r)
		} else {
			result.WriteRune('_')
		}
	}

	return result.String()
}

func unsafeNameChar(r rune) bool {
	return r == '/' || r == '\\' || r == '`' || r < 0x20
}

// IDDirsPath generates the path for an id-dirs backup.
func IDDirsPath(dest, photoID, ext string) string {
	sum := md5.Sum([]byte(photoID))
	hash := hex.EncodeToString(sum[:])

	return filepath.Join(dest, hash[0:2], hash[2:4], photoID, photoID+"."+ext)
}
