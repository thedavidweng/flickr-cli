package checksum

import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"sync"
)

const streamHashBufferSize = 64 * 1024

type streamHashBuffer [streamHashBufferSize]byte

var streamHashBuffers = sync.Pool{
	New: func() any {
		return new(streamHashBuffer)
	},
}

// FileHash computes the hash of a file using the specified algorithm.
func FileHash(path, algorithm string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("opening file: %w", err)
	}
	defer func() { _ = f.Close() }()

	return StreamHash(f, algorithm)
}

func StreamHash(r io.Reader, algorithm string) (string, error) {
	if err := ValidateAlgorithm(algorithm); err != nil {
		return "", err
	}

	var h hash.Hash
	switch algorithm {
	case "md5":
		h = md5.New()
	case "sha1":
		h = sha1.New()
	}

	buf, ok := streamHashBuffers.Get().(*streamHashBuffer)
	if !ok {
		panic("unexpected stream hash buffer type")
	}
	defer streamHashBuffers.Put(buf)

	if _, err := io.CopyBuffer(h, r, buf[:]); err != nil {
		return "", fmt.Errorf("hashing stream: %w", err)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// ValidateAlgorithm checks if the hash algorithm is supported.
func ValidateAlgorithm(algorithm string) error {
	switch algorithm {
	case "md5", "sha1":
		return nil
	default:
		return fmt.Errorf("unsupported hash algorithm: %s (supported: md5, sha1)", algorithm)
	}
}
