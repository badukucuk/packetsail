package tls

import "testing"

func TestParseClientHello(t *testing.T) {
	extensions := []byte{
		// Supported groups extension.
		0, 10, 0, 4, 0, 2, 0, 29,

		// SNI extension containing example.com.
		0, 0, 0, 16, 0, 14, 0, 0, 11,
	}

	extensions = append(extensions, "example.com"...)
	hello := buildClientHello(extensions)

	name, offset, err := ParseClientHello(hello)
	if err != nil {
		t.Fatal(err)
	}

	if name != "example.com" || offset != len(hello)-len("example.com") {
		t.Fatalf("unexpected SNI: %q at offset %d", name, offset)
	}

	if _, _, err := ParseClientHello(hello[:len(hello)-1]); err == nil {
		t.Fatal("expected an error for incomplete ClientHello")
	}

	if _, _, err := ParseClientHello(buildClientHello(nil)); err == nil {
		t.Fatal("expected an error for missing SNI")
	}
}

func buildClientHello(extensions []byte) []byte {
	// Handshake header and legacy version.
	data := []byte{1, 0, 0, 0, 3, 3}

	// Random.
	data = append(data, make([]byte, 32)...)

	// Session ID, cipher suites and compression methods.
	data = append(data, 0, 0, 2, 0xc0, 0x2f, 1, 0)

	// Extensions length and payload.
	data = append(data, byte(len(extensions)>>8), byte(len(extensions)))
	data = append(data, extensions...)

	length := len(data) - 4
	data[1] = byte(length >> 16)
	data[2] = byte(length >> 8)
	data[3] = byte(length)

	return data
}

func TestRejectMalformedClientHello(t *testing.T) {
	tests := []struct {
		name       string
		extensions []byte
	}{
		{"truncated extension", []byte{0, 0, 0, 16}},
		{"empty hostname", []byte{0, 0, 0, 5, 0, 3, 0, 0, 0}},
		{"invalid hostname length", []byte{0, 0, 0, 6, 0, 4, 0, 0, 2, 'a'}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hello := buildClientHello(tt.extensions)

			name, offset, err := ParseClientHello(hello)
			if err == nil || name != "" || offset != 0 {
				t.Fatal("malformed ClientHello must be rejected")
			}
		})
	}
}
