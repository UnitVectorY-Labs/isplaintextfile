package isplaintextfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func TestPlaintextMethods(t *testing.T) {
	// Each test case now specifies:
	// - content: the full file content as a byte slice.
	// - unlimitedExpected: the expected result when analyzing the entire content.
	// - limitedExpected: the expected result when analyzing only the first limitKB kilobytes.
	// - limitKB: the kilobyte limit for the limited‑length variants; if zero, we set it high enough to cover the content.
	tests := []struct {
		name              string
		content           []byte
		unlimitedExpected bool
		limitedExpected   bool
		limitKB           int // the limit in KB
	}{
		{
			name:              "plain ASCII text",
			content:           []byte("Hello, World!\n"),
			unlimitedExpected: true,
			limitedExpected:   true,
			limitKB:           0, // no explicit limit needed (content is small)
		},
		{
			name:              "text with emoji",
			content:           []byte("Hello 👋 World! 🌍\n"),
			unlimitedExpected: true,
			limitedExpected:   true,
			limitKB:           0,
		},
		{
			name:              "text with Chinese characters",
			content:           []byte("你好，世界！\n"),
			unlimitedExpected: true,
			limitedExpected:   true,
			limitKB:           0,
		},
		{
			name:              "binary content",
			content:           []byte{0x00, 0x01, 0x02, 0x03},
			unlimitedExpected: false,
			limitedExpected:   false,
			limitKB:           0,
		},
		{
			name:              "text with control characters",
			content:           []byte{'H', 'e', 'l', 'l', 'o', 0x07},
			unlimitedExpected: false,
			limitedExpected:   false,
			limitKB:           0,
		},
		{
			name:              "large text file",
			content:           bytes.Repeat([]byte("Large plain text content\n"), 1000), // ~23KB text
			unlimitedExpected: true,
			limitedExpected:   true,
			limitKB:           0,
		},
		{
			name: "partial binary after limit",
			content: func() []byte {
				// First 1024 bytes are valid text, then a few invalid (binary) bytes are appended.
				validPart := bytes.Repeat([]byte("A"), 1024) // 1 KB valid text
				binaryPart := []byte{0x00, 0x01, 0x02, 0x03}
				return append(validPart, binaryPart...)
			}(),
			unlimitedExpected: false, // full content includes binary → not plaintext
			limitedExpected:   true,  // limiting to 1 KB sees only valid text
			limitKB:           1,     // limit to 1 KB
		},
	}

	for _, tt := range tests {
		t.Run("Bytes_"+tt.name, func(t *testing.T) {
			// 1. Test the in-memory bytes variant (always processes the entire byte slice).
			res, err := Bytes(tt.content)
			if err != nil {
				t.Errorf("Bytes() error: %v", err)
			}
			if res != tt.unlimitedExpected {
				t.Errorf("Bytes() = %v, want %v", res, tt.unlimitedExpected)
			}
		})
	}

	for _, tt := range tests {
		t.Run("Reader_"+tt.name, func(t *testing.T) {
			// 2. Test the io.Reader variant (unlimited).
			reader := bytes.NewReader(tt.content)
			res, err := Reader(reader)
			if err != nil {
				t.Errorf("Reader() error: %v", err)
			}
			if res != tt.unlimitedExpected {
				t.Errorf("Reader() = %v, want %v", res, tt.unlimitedExpected)
			}
		})
	}

	for _, tt := range tests {
		t.Run("ReaderPreview_"+tt.name, func(t *testing.T) {
			// For tests where no explicit limit is set, use a limit high enough to cover the entire content.
			limitKB := tt.limitKB
			if limitKB == 0 {
				limitKB = (len(tt.content) + 1023) / 1024
			}

			// 3. Test the io.Reader-with-limit variant (limit specified in KB).
			reader := bytes.NewReader(tt.content)
			res, err := ReaderPreview(reader, limitKB)
			if err != nil {
				t.Errorf("ReaderPreview() error: %v", err)
			}
			if res != tt.limitedExpected {
				t.Errorf("ReaderPreview() = %v, want %v", res, tt.limitedExpected)
			}

			// Test the io.Reader with a limit that is larger than the content.
			reader = bytes.NewReader(tt.content)
			res, err = ReaderPreview(reader, len(tt.content)+10)
			if err != nil {
				t.Errorf("ReaderPreview() error: %v", err)
			}
			if res != tt.unlimitedExpected {
				t.Errorf("ReaderPreview() = %v, want %v", res, tt.unlimitedExpected)
			}

		})
	}

	for _, tt := range tests {
		t.Run("File_"+tt.name, func(t *testing.T) {
			// For file-based tests, create a temporary file with the test content.
			tmpfile, err := os.CreateTemp("", "plaintext_test")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpfile.Name())

			if _, err := tmpfile.Write(tt.content); err != nil {
				t.Fatalf("Failed to write to temp file: %v", err)
			}
			if err := tmpfile.Close(); err != nil {
				t.Fatalf("Failed to close temp file: %v", err)
			}

			// 4. Test the file path variant (unlimited).
			res, err := File(tmpfile.Name())
			if err != nil {
				t.Errorf("File() error: %v", err)
			}
			if res != tt.unlimitedExpected {
				t.Errorf("File() = %v, want %v", res, tt.unlimitedExpected)
			}

		})
	}

	for _, tt := range tests {
		t.Run("FilePreview_"+tt.name, func(t *testing.T) {
			// For tests where no explicit limit is set, use a limit high enough to cover the entire content.
			limitKB := tt.limitKB
			if limitKB == 0 {
				limitKB = (len(tt.content) + 1023) / 1024
			}

			// For file-based tests, create a temporary file with the test content.
			tmpfile, err := os.CreateTemp("", "plaintext_test")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpfile.Name())

			if _, err := tmpfile.Write(tt.content); err != nil {
				t.Fatalf("Failed to write to temp file: %v", err)
			}
			if err := tmpfile.Close(); err != nil {
				t.Fatalf("Failed to close temp file: %v", err)
			}

			// 5. Test the file path-with-limit variant (limit specified in KB).
			res, err := FilePreview(tmpfile.Name(), limitKB)
			if err != nil {
				t.Errorf("FilePreview() error: %v", err)
			}
			if res != tt.limitedExpected {
				t.Errorf("FilePreview() = %v, want %v", res, tt.limitedExpected)
			}

			// Test the path-with-limit variant with a limit that is larger than the content.
			res, err = FilePreview(tmpfile.Name(), len(tt.content)+10)
			if err != nil {
				t.Errorf("FilePreview() error: %v", err)
			}
			if res != tt.unlimitedExpected {
				t.Errorf("FilePreview() = %v, want %v", res, tt.unlimitedExpected)
			}
		})
	}
}

func writeTestFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("os.WriteFile() error: %v", err)
	}
	return path
}

func TestControlCharacters(t *testing.T) {
	for c := byte(0); c < 0x80; c++ {
		expected := c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7F)
		res, err := Bytes([]byte{'A', c, 'B'})
		if err != nil {
			t.Fatalf("Bytes() error for 0x%02X: %v", c, err)
		}
		if res != expected {
			t.Errorf("Bytes() for 0x%02X = %v, want %v", c, res, expected)
		}
	}

	delData := []byte("Hello\x7FWorld")
	delPath := writeTestFile(t, "del.txt", delData)

	if res, err := Reader(bytes.NewReader(delData)); err != nil || res {
		t.Errorf("Reader(DEL) = (%v, %v), want (false, nil)", res, err)
	}
	if res, err := ReaderPreview(bytes.NewReader(delData), 1); err != nil || res {
		t.Errorf("ReaderPreview(DEL) = (%v, %v), want (false, nil)", res, err)
	}
	if res, err := File(delPath); err != nil || res {
		t.Errorf("File(DEL) = (%v, %v), want (false, nil)", res, err)
	}
	if res, err := FilePreview(delPath, 1); err != nil || res {
		t.Errorf("FilePreview(DEL) = (%v, %v), want (false, nil)", res, err)
	}
}

func TestEmptyContent(t *testing.T) {
	emptyPath := writeTestFile(t, "empty.txt", nil)

	if res, err := Bytes(nil); err != nil || !res {
		t.Errorf("Bytes(nil) = (%v, %v), want (true, nil)", res, err)
	}
	if res, err := Bytes([]byte{}); err != nil || !res {
		t.Errorf("Bytes(empty) = (%v, %v), want (true, nil)", res, err)
	}
	if res, err := Reader(bytes.NewReader(nil)); err != nil || !res {
		t.Errorf("Reader(empty) = (%v, %v), want (true, nil)", res, err)
	}
	if res, err := ReaderPreview(bytes.NewReader(nil), 1); err != nil || !res {
		t.Errorf("ReaderPreview(empty) = (%v, %v), want (true, nil)", res, err)
	}
	if res, err := File(emptyPath); err != nil || !res {
		t.Errorf("File(empty) = (%v, %v), want (true, nil)", res, err)
	}
	if res, err := FilePreview(emptyPath, 1); err != nil || !res {
		t.Errorf("FilePreview(empty) = (%v, %v), want (true, nil)", res, err)
	}
}

func TestSpecialValidUTF8(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "whitespace only", data: []byte("\t\n\r \t\n")},
		{name: "UTF-8 BOM", data: []byte("\xef\xbb\xbfHello, World!")},
		{name: "replacement character", data: []byte("Hello \xef\xbf\xbd World")},
		{name: "mixed ASCII and multibyte", data: []byte("Hello\t世界\n🌍\rEnd")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Bytes(tt.data)
			if err != nil {
				t.Fatalf("Bytes() error: %v", err)
			}
			if !res {
				t.Errorf("Bytes(%q) = false, want true", tt.data)
			}
		})
	}
}

func TestInvalidPreviewMaxKB(t *testing.T) {
	validData := []byte("Hello, World!")
	binaryData := []byte{0x00, 0x01, 0x02}
	binaryPath := writeTestFile(t, "binary.bin", binaryData)

	for _, maxKB := range []int{0, -1, -5} {
		for _, data := range [][]byte{validData, binaryData} {
			res, err := ReaderPreview(bytes.NewReader(data), maxKB)
			if err == nil {
				t.Errorf("ReaderPreview(maxKB=%d) expected error, got nil", maxKB)
			}
			if res {
				t.Errorf("ReaderPreview(maxKB=%d) = true, want false", maxKB)
			}
		}

		res, err := FilePreview(binaryPath, maxKB)
		if err == nil {
			t.Errorf("FilePreview(maxKB=%d) expected error, got nil", maxKB)
		}
		if res {
			t.Errorf("FilePreview(maxKB=%d) = true, want false", maxKB)
		}

		// FilePreview must validate maxKB <= 0 before opening the file.
		nonexistent := filepath.Join(t.TempDir(), "does-not-exist.txt")
		res, err = FilePreview(nonexistent, maxKB)
		if err == nil || os.IsNotExist(err) {
			t.Errorf("FilePreview(nonexistent, maxKB=%d) error = %v, want invalid maxKB error", maxKB, err)
		}
		if res {
			t.Errorf("FilePreview(nonexistent, maxKB=%d) = true, want false", maxKB)
		}
	}
}

func TestPreviewMultibyteSplitAtBoundary(t *testing.T) {
	tests := []struct {
		name     string
		filler   int
		trailing []byte
	}{
		{name: "2-byte split 1/2 (C3)", filler: 1023, trailing: []byte("é")},
		{name: "3-byte split 1/3 (E4)", filler: 1023, trailing: []byte("你")},
		{name: "3-byte split 2/3 (E4 BD)", filler: 1022, trailing: []byte("你")},
		{name: "3-byte split 2/3 (E0 A0)", filler: 1022, trailing: []byte("\u0800")},
		{name: "3-byte split 2/3 (ED 9F)", filler: 1022, trailing: []byte("\uD7FF")},
		{name: "4-byte split 1/4 (F0)", filler: 1023, trailing: []byte("🌍")},
		{name: "4-byte split 2/4 (F0 9F)", filler: 1022, trailing: []byte("🌍")},
		{name: "4-byte split 3/4 (F0 9F 8C)", filler: 1021, trailing: []byte("🌍")},
		{name: "4-byte split 3/4 (F1)", filler: 1021, trailing: []byte("\U00040000")},
		{name: "4-byte split 3/4 (F4 8F)", filler: 1021, trailing: []byte("\U0010FFFF")},
		{name: "4-byte complete at boundary", filler: 1020, trailing: []byte("🌍")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := append(bytes.Repeat([]byte("A"), tt.filler), tt.trailing...)

			if res, err := Bytes(content); err != nil || !res {
				t.Fatalf("Bytes() = (%v, %v), want (true, nil)", res, err)
			}

			r := bytes.NewReader(content)
			if res, err := ReaderPreview(r, 1); err != nil || !res {
				t.Errorf("ReaderPreview() = (%v, %v), want (true, nil)", res, err)
			}
			// Verify ReaderPreview never reads past maxKB*1024 bytes.
			bytesRead := len(content) - r.Len()
			if bytesRead > 1024 {
				t.Errorf("ReaderPreview() read %d bytes, want <= 1024", bytesRead)
			}

			path := writeTestFile(t, "split.txt", content)
			if res, err := FilePreview(path, 1); err != nil || !res {
				t.Errorf("FilePreview() = (%v, %v), want (true, nil)", res, err)
			}
		})
	}
}

func TestPreviewInvalidUTF8NotTrimmed(t *testing.T) {
	pad := func(n int, suffix ...byte) []byte {
		return append(bytes.Repeat([]byte("A"), n), suffix...)
	}

	tests := []struct {
		name string
		data []byte
	}{
		// Short inputs that hit EOF before the 1KB limit must never be trimmed.
		{name: "short 0xFF 0xFE 0xFD", data: []byte{0xFF, 0xFE, 0xFD}},
		{name: "short text + 0xFF 0xFE 0xFD", data: []byte("hello\xFF\xFE\xFD")},
		{name: "short incomplete 3-byte prefix", data: []byte{0xE4, 0xBD}},
		{name: "short text + incomplete 2-byte prefix", data: []byte("Hello\xC3")},
		{name: "short stray continuation bytes", data: []byte{0x80, 0x81, 0x82, 0x83}},
		{name: "short overlong encoding", data: []byte{0xC0, 0xAF}},
		{name: "short 0xFE 0xFF", data: []byte{0xFE, 0xFF}},

		// Exact 1KB inputs ending in invalid UTF-8 sequences must not be trimmed.
		{name: "boundary 0xFF 0xFE 0xFD", data: pad(1021, 0xFF, 0xFE, 0xFD)},
		{name: "boundary stray continuation byte", data: pad(1023, 0x80)},
		{name: "boundary invalid lead 0xC0", data: pad(1023, 0xC0)},
		{name: "boundary invalid lead 0xC1", data: pad(1023, 0xC1)},
		{name: "boundary invalid lead 0xF5", data: pad(1023, 0xF5)},
		{name: "boundary overlong 3-byte E0 80", data: pad(1022, 0xE0, 0x80)},
		{name: "boundary UTF-16 surrogate ED A0", data: pad(1022, 0xED, 0xA0)},
		{name: "boundary overlong 4-byte F0 80", data: pad(1022, 0xF0, 0x80)},
		{name: "boundary overlong 4-byte F0 80 80", data: pad(1021, 0xF0, 0x80, 0x80)},
		{name: "boundary out-of-range 4-byte F4 90", data: pad(1022, 0xF4, 0x90)},
		{name: "boundary out-of-range 4-byte F4 90 80", data: pad(1021, 0xF4, 0x90, 0x80)},
		{name: "boundary complete 2-byte + stray cont", data: pad(1021, 0xC3, 0xA9, 0x80)},
		{name: "boundary two incomplete leads C3 E4", data: pad(1022, 0xC3, 0xE4)},

		// Earlier binary/invalid bytes must still fail even when a valid split occurs at boundary.
		{name: "earlier NUL + boundary split", data: append([]byte{0x00}, pad(1022, 0xC3)...)},
		{name: "earlier invalid UTF-8 + boundary split", data: append([]byte{0xFF}, pad(1022, 0xC3)...)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res, err := Bytes(tt.data); err != nil || res {
				t.Errorf("Bytes() = (%v, %v), want (false, nil)", res, err)
			}
			if res, err := Reader(bytes.NewReader(tt.data)); err != nil || res {
				t.Errorf("Reader() = (%v, %v), want (false, nil)", res, err)
			}
			if res, err := ReaderPreview(bytes.NewReader(tt.data), 1); err != nil || res {
				t.Errorf("ReaderPreview() = (%v, %v), want (false, nil)", res, err)
			}

			path := writeTestFile(t, "invalid.bin", tt.data)
			if res, err := File(path); err != nil || res {
				t.Errorf("File() = (%v, %v), want (false, nil)", res, err)
			}
			if res, err := FilePreview(path, 1); err != nil || res {
				t.Errorf("FilePreview() = (%v, %v), want (false, nil)", res, err)
			}
		})
	}
}

func TestIsIncompleteUTF8Prefix(t *testing.T) {
	cases := []struct {
		p    []byte
		want bool
	}{
		{nil, false},
		{[]byte{}, false},
		{[]byte{0xF0, 0x9F, 0x8C, 0x8D}, false}, // length 4 (complete)
		{[]byte{0x41}, false},                   // ASCII
		{[]byte{0x80}, false},                   // continuation
		{[]byte{0xC0}, false},                   // overlong lead
		{[]byte{0xC1}, false},                   // overlong lead
		{[]byte{0xF5}, false},                   // > U+10FFFF lead
		{[]byte{0xFF}, false},                   // invalid byte
		{[]byte{0xC2}, true},                    // 2-byte prefix
		{[]byte{0xC2, 0x80}, false},             // complete 2-byte
		{[]byte{0xE0, 0x9F}, false},             // overlong 3-byte
		{[]byte{0xE0, 0xA0}, true},              // valid 3-byte prefix
		{[]byte{0xED, 0x9F}, true},              // valid 3-byte prefix
		{[]byte{0xED, 0xA0}, false},             // surrogate
		{[]byte{0xF0, 0x8F}, false},             // overlong 4-byte
		{[]byte{0xF0, 0x90}, true},              // valid 4-byte prefix
		{[]byte{0xF0, 0x90, 0x7F}, false},       // invalid 3rd byte
		{[]byte{0xF0, 0x90, 0xC0}, false},       // invalid 3rd byte
		{[]byte{0xF0, 0x90, 0x80}, true},        // valid 3-of-4 prefix
		{[]byte{0xF4, 0x8F, 0xBF}, true},        // U+10FFFF prefix
		{[]byte{0xF4, 0x90}, false},             // > U+10FFFF
	}

	for _, tc := range cases {
		if got := isIncompleteUTF8Prefix(tc.p); got != tc.want {
			t.Errorf("isIncompleteUTF8Prefix(% X) = %v, want %v", tc.p, got, tc.want)
		}
	}

	// Every proper prefix of every valid multi-byte Unicode rune must return true,
	// and the complete encoding must return false.
	var buf [utf8.UTFMax]byte
	for r := rune(0x80); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		n := utf8.EncodeRune(buf[:], r)
		for k := 1; k < n; k++ {
			if !isIncompleteUTF8Prefix(buf[:k]) {
				t.Fatalf("isIncompleteUTF8Prefix(% X) for U+%04X = false, want true", buf[:k], r)
			}
		}
		if isIncompleteUTF8Prefix(buf[:n]) {
			t.Fatalf("isIncompleteUTF8Prefix(% X) for complete U+%04X = true, want false", buf[:n], r)
		}
	}
}

func TestTrimIncompleteUTF8(t *testing.T) {
	if got := trimIncompleteUTF8(nil); len(got) != 0 {
		t.Errorf("trimIncompleteUTF8(nil) = % X, want empty", got)
	}
	if got := trimIncompleteUTF8([]byte{0x80, 0x81}); !bytes.Equal(got, []byte{0x80, 0x81}) {
		t.Errorf("trimIncompleteUTF8(cont only) = % X, want unchanged", got)
	}
	if got := trimIncompleteUTF8([]byte{'A', 0xF0, 0x9F, 0x8C}); !bytes.Equal(got, []byte{'A'}) {
		t.Errorf("trimIncompleteUTF8(valid prefix) = % X, want 'A'", got)
	}
	if got := trimIncompleteUTF8([]byte("A🌍")); !bytes.Equal(got, []byte("A🌍")) {
		t.Errorf("trimIncompleteUTF8(complete emoji) = % X, want unchanged", got)
	}
}

type errReader struct{}

func (e *errReader) Read(p []byte) (int, error) {
	return 0, errors.New("simulated read error")
}

type partialErrReader struct {
	data []byte
	read bool
}

func (p *partialErrReader) Read(buf []byte) (int, error) {
	if !p.read {
		p.read = true
		return copy(buf, p.data), nil
	}
	return 0, errors.New("simulated partial read error")
}

func TestErrorHandling(t *testing.T) {
	nonexistent := filepath.Join(t.TempDir(), "nonexistent.txt")

	if res, err := File(nonexistent); err == nil || res {
		t.Errorf("File(nonexistent) = (%v, %v), want (false, error)", res, err)
	}
	if res, err := FilePreview(nonexistent, 1); err == nil || res {
		t.Errorf("FilePreview(nonexistent) = (%v, %v), want (false, error)", res, err)
	}
	if res, err := Reader(&errReader{}); err == nil || res {
		t.Errorf("Reader(errReader) = (%v, %v), want (false, error)", res, err)
	}
	if res, err := ReaderPreview(&errReader{}, 1); err == nil || res {
		t.Errorf("ReaderPreview(errReader) = (%v, %v), want (false, error)", res, err)
	}
	if res, err := Reader(&partialErrReader{data: []byte("Hello")}); err == nil || res {
		t.Errorf("Reader(partialErrReader) = (%v, %v), want (false, error)", res, err)
	}
}
