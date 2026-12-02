package fsx

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

// Digest algorithms shared by the checksum tool and the verification layer.
// They live in this platform package, below both, so the tool can depend on
// verification without verification having to import the tool's domain.
const (
	DigestAlgorithmSHA256 = "sha256"
	DigestAlgorithmSHA1   = "sha1"
	DigestAlgorithmMD5    = "md5"

	// digestReadBufferSize is the streaming chunk size. 4 MB keeps syscall
	// overhead low without ever holding a whole file in memory.
	digestReadBufferSize = 4 << 20
)

// ErrUnknownDigestAlgorithm reports an algorithm this package does not hash.
var ErrUnknownDigestAlgorithm = errors.New("fsx: unknown digest algorithm")

// DigestAlgorithms returns the supported algorithms in the order the UI lists
// them: strongest first.
func DigestAlgorithms() []string {
	return []string{DigestAlgorithmSHA256, DigestAlgorithmSHA1, DigestAlgorithmMD5}
}

// NormalizeDigestAlgorithm trims and lowercases a caller-supplied name and
// reports whether it is a supported algorithm.
func NormalizeDigestAlgorithm(raw string) (string, bool) {
	switch normalized := strings.ToLower(strings.TrimSpace(raw)); normalized {
	case DigestAlgorithmSHA256, DigestAlgorithmSHA1, DigestAlgorithmMD5:
		return normalized, true
	default:
		return "", false
	}
}

// DigestAlgorithmLabel returns the display name of an algorithm, e.g. SHA-256.
func DigestAlgorithmLabel(algorithm string) string {
	switch normalized, _ := NormalizeDigestAlgorithm(algorithm); normalized {
	case DigestAlgorithmSHA256:
		return "SHA-256"
	case DigestAlgorithmSHA1:
		return "SHA-1"
	case DigestAlgorithmMD5:
		return "MD5"
	default:
		return strings.ToUpper(strings.TrimSpace(algorithm))
	}
}

// DigestHexLength returns the hex digest length for a supported algorithm.
func DigestHexLength(algorithm string) (int, bool) {
	hasher, ok := newDigestHasher(algorithm)
	if !ok {
		return 0, false
	}

	return hasher.Size() * 2, true
}

// IsDigestHex reports whether digest is a hex digest of the algorithm's length.
// Case is not significant.
func IsDigestHex(algorithm, digest string) bool {
	expectedLength, ok := DigestHexLength(algorithm)
	if !ok {
		return false
	}

	trimmed := strings.TrimSpace(digest)
	if len(trimmed) != expectedLength {
		return false
	}
	_, err := hex.DecodeString(trimmed)

	return err == nil
}

// DigestFile streams path through the algorithm in fixed-size chunks and
// returns the lowercase hex digest plus the number of bytes hashed. The whole
// file is never loaded into memory, and ctx is checked between chunks so a
// canceled job stops reading a large file promptly.
func DigestFile(ctx context.Context, path, algorithm string) (string, int64, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", 0, errors.New("fsx: digest file: path is empty")
	}

	hasher, ok := newDigestHasher(algorithm)
	if !ok {
		return "", 0, fmt.Errorf("%w: %q", ErrUnknownDigestAlgorithm, algorithm)
	}

	file, err := os.Open(trimmed)
	if err != nil {
		return "", 0, err
	}
	defer func() {
		_ = file.Close()
	}()

	buffer := make([]byte, digestReadBufferSize)
	var total int64
	for {
		if ctx != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", 0, ctxErr
			}
		}

		read, readErr := file.Read(buffer)
		if read > 0 {
			// hash.Hash never returns a write error.
			_, _ = hasher.Write(buffer[:read])
			total += int64(read)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", 0, readErr
		}
	}

	return hex.EncodeToString(hasher.Sum(nil)), total, nil
}

func newDigestHasher(algorithm string) (hash.Hash, bool) {
	switch normalized, _ := NormalizeDigestAlgorithm(algorithm); normalized {
	case DigestAlgorithmSHA256:
		return sha256.New(), true
	case DigestAlgorithmSHA1:
		return sha1.New(), true
	case DigestAlgorithmMD5:
		return md5.New(), true
	default:
		return nil, false
	}
}
