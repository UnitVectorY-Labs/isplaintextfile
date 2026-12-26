package isplaintextfile

import (
	"errors"
	"io"
	"os"
	"unicode/utf8"
)

// isBufferPlaintext examines a slice of bytes and returns whether it appears to be valid plaintext.
func isBufferPlaintext(buffer []byte) bool {
	if !utf8.Valid(buffer) {
		return false
	}

	pos := 0
	for pos < len(buffer) {
		r, size := utf8.DecodeRune(buffer[pos:])

		// Check for control characters (except whitespace)
		if (r < 32 && r != '\n' && r != '\r' && r != '\t') || r == 0x7F {
			return false
		}

		pos += size
	}
	return true
}

// isIncompleteUTF8Prefix reports whether p is a valid proper prefix of a
// multi-byte UTF-8 sequence (per RFC 3629) that could be completed with
// additional continuation bytes.
func isIncompleteUTF8Prefix(p []byte) bool {
	if len(p) == 0 || len(p) > 3 {
		return false
	}

	b0 := p[0]
	var expectedLen int
	var minB1, maxB1 byte = 0x80, 0xBF

	switch {
	case b0 >= 0xC2 && b0 <= 0xDF:
		expectedLen = 2
	case b0 == 0xE0:
		expectedLen = 3
		minB1 = 0xA0
	case b0 >= 0xE1 && b0 <= 0xEC, b0 >= 0xEE && b0 <= 0xEF:
		expectedLen = 3
	case b0 == 0xED:
		expectedLen = 3
		maxB1 = 0x9F
	case b0 == 0xF0:
		expectedLen = 4
		minB1 = 0x90
	case b0 >= 0xF1 && b0 <= 0xF3:
		expectedLen = 4
	case b0 == 0xF4:
		expectedLen = 4
		maxB1 = 0x8F
	default:
		return false
	}

	if len(p) >= expectedLen {
		return false
	}
	if len(p) >= 2 && (p[1] < minB1 || p[1] > maxB1) {
		return false
	}
	if len(p) == 3 && (p[2] < 0x80 || p[2] > 0xBF) {
		return false
	}
	return true
}

// trimIncompleteUTF8 removes a single trailing incomplete UTF-8 sequence from
// data if one is present. It is only called when preview mode reached its read
// limit and may have split a multi-byte character at the boundary.
func trimIncompleteUTF8(data []byte) []byte {
	end := len(data)
	start := end - 1
	for start >= 0 && end-start < 3 && (data[start]&0xC0) == 0x80 {
		start--
	}
	if start >= 0 && isIncompleteUTF8Prefix(data[start:]) {
		return data[:start]
	}
	return data
}

// isPlaintextFromReader reads from the given reader and checks if the content is valid plaintext.
// When maxBytes > 0, at most maxBytes bytes are read and a trailing incomplete UTF-8 sequence
// is trimmed if the read limit was reached.
func isPlaintextFromReader(reader io.Reader, maxBytes int64) (bool, error) {
	if maxBytes > 0 {
		reader = io.LimitReader(reader, maxBytes)
	}

	buffer := make([]byte, 0, 32*1024)
	tempBuf := make([]byte, 1024)

	for {
		n, err := reader.Read(tempBuf)
		if n > 0 {
			buffer = append(buffer, tempBuf[:n]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
	}

	if len(buffer) == 0 {
		return true, nil
	}

	if maxBytes > 0 && int64(len(buffer)) == maxBytes {
		buffer = trimIncompleteUTF8(buffer)
	}

	return isBufferPlaintext(buffer), nil
}

// Bytes checks if the provided byte slice is valid plaintext.
func Bytes(data []byte) (bool, error) {
	// In-memory data: no IO error is expected.
	return isBufferPlaintext(data), nil
}

// File opens the file at the given path and checks if its entire content is plaintext.
func File(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	return isPlaintextFromReader(file, 0)
}

// FilePreview opens the file at the given path, reads up to maxKB kilobytes,
// and checks if that portion of the file is plaintext.
func FilePreview(path string, maxKB int) (bool, error) {
	if maxKB <= 0 {
		return false, errors.New("invalid length: maxKB must be greater than 0")
	}

	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	return isPlaintextFromReader(file, int64(maxKB)*1024)
}

// Reader checks if the content provided by the io.Reader is plaintext.
func Reader(reader io.Reader) (bool, error) {
	return isPlaintextFromReader(reader, 0)
}

// ReaderPreview checks if the content provided by the io.Reader is plaintext,
// reading only up to maxKB kilobytes from the reader.
func ReaderPreview(reader io.Reader, maxKB int) (bool, error) {
	if maxKB <= 0 {
		return false, errors.New("invalid length: maxKB must be greater than 0")
	}

	return isPlaintextFromReader(reader, int64(maxKB)*1024)
}
