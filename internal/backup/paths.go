package backup

import (
	"crypto/md5"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const hexDigits = "0123456789abcdef"

var reservedNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// SafeName sanitizes a string for use as a filename.
func SafeName(input, fallback string) string {
	if alreadySafeName(input) {
		return input
	}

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
	if isReservedName(s) {
		s += "_"
	}
	if s == "" {
		return fallback
	}
	if alreadySafeName(s) {
		return s
	}

	var result strings.Builder
	result.Grow(len(s))
	for _, r := range s {
		if safeNameChar(r) {
			result.WriteRune(r)
		} else {
			result.WriteRune('_')
		}
	}

	return result.String()
}

func alreadySafeName(s string) bool {
	if s == "" {
		return false
	}

	first := true
	var last rune
	for i := 0; i < len(s); {
		var r rune
		var size int
		if c := s[i]; c < utf8.RuneSelf {
			if !safeNameASCII(c) {
				return false
			}
			r = rune(c)
			size = 1
		} else {
			r, size = utf8.DecodeRuneInString(s[i:])
			if !safeNameChar(r) {
				return false
			}
		}
		if first && nameSpace(r) {
			return false
		}
		first = false
		last = r
		i += size
	}
	if nameSpace(last) || last == '.' {
		return false
	}
	return !isReservedName(s)
}

func safeNameASCII(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == ' '
}

func nameSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r == ' '
	}
	return unicode.IsSpace(r)
}

func safeNameChar(r rune) bool {
	return !unsafeNameChar(r) && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' || r == ' ')
}

func isReservedName(s string) bool {
	if len(s) < 3 || len(s) > 4 {
		return false
	}
	var upper [4]byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		upper[i] = c
	}
	_, reserved := reservedNames[string(upper[:len(s)])]
	return reserved
}

func unsafeNameChar(r rune) bool {
	return r == '/' || r == '\\' || r == '`' || r < 0x20
}

// IDDirsPath generates the path for an id-dirs backup.
func IDDirsPath(dest, photoID, ext string) string {
	sum := md5.Sum([]byte(photoID))
	var hash [4]byte
	hash[0] = hexDigits[sum[0]>>4]
	hash[1] = hexDigits[sum[0]&0x0f]
	hash[2] = hexDigits[sum[1]>>4]
	hash[3] = hexDigits[sum[1]&0x0f]
	if canJoinIDDirsFast(dest, photoID, ext) {
		separator := string(filepath.Separator)
		return dest + separator + string(hash[0:2]) + separator + string(hash[2:4]) + separator + photoID + separator + photoID + "." + ext
	}
	return filepath.Join(dest, string(hash[0:2]), string(hash[2:4]), photoID, photoID+"."+ext)
}

func canJoinIDDirsFast(dest, photoID, ext string) bool {
	if filepath.Separator != '/' && (strings.ContainsRune(dest, '/') || strings.ContainsRune(photoID, '/') || strings.ContainsRune(ext, '/') || strings.ContainsRune(dest, ':')) {
		return false
	}
	return dest != "" && dest != "." && filepath.Clean(dest) == dest && !strings.HasSuffix(dest, string(filepath.Separator)) && simplePathElement(photoID) && noPathSeparator(ext)
}

func simplePathElement(s string) bool {
	return s != "" && s != "." && s != ".." && noPathSeparator(s)
}

func noPathSeparator(s string) bool {
	for i := 0; i < len(s); i++ {
		if isPathSeparator(s[i]) {
			return false
		}
	}
	return true
}

func isPathSeparator(c byte) bool {
	return c == '/' || (filepath.Separator != '/' && c == byte(filepath.Separator))
}
