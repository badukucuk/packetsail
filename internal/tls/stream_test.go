package tls

import (
	"bytes"
	"encoding/binary"
	"testing"
	"testing/iotest"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

func TestReadSplitClientHello(t *testing.T) {
	extensions := []byte{0, 0, 0, 16, 0, 14, 0, 0, 11}
	extensions = append(extensions, "example.com"...)

	hello := buildClientHello(extensions)

	record := []byte{22, 3, 1, 0, 0}
	binary.BigEndian.PutUint16(record[3:5], uint16(len(hello)))
	record = append(record, hello...)

	// Simulate a ClientHello spanning multiple TLS records.
	first, second, err := SplitRecord(record, 10)
	if err != nil {
		t.Fatal(err)
	}

	reader := iotest.OneByteReader(bytes.NewReader(append(first, second...)))

	name, records, err := ReadSplitClientHello(reader)
	if err != nil {
		t.Fatal(err)
	}

	if name != "example.com" {
		t.Fatalf("unexpected server name: %s", name)
	}

	if len(records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(records))
	}

	split := len(records[0]) + len(records[1]) - 2*recordHeaderSize

	if split != len(hello)-len(name)+1 {
		t.Fatal("incorrect SNI split position")
	}

	// Verify that the original handshake content remains unchanged.
	var reconstructed []byte
	for _, record := range records {
		reconstructed = append(reconstructed, record[5:]...)
	}

	if !bytes.Equal(reconstructed, hello) {
		t.Fatal("handshake content changed")
	}
}

func TestRejectInvalidTLSStream(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"truncated header", []byte{22, 3}, "connection closed"},
		{"truncated payload", []byte{22, 3, 1, 0, 2, 1}, "connection closed"},
		{"unexpected record type", []byte{23, 3, 1, 0, 1}, "expected TLS handshake record"},
		{"empty record", []byte{22, 3, 1, 0, 0}, "invalid TLS record length"},
		{"oversized record", []byte{22, 3, 1, 0x40, 1}, "invalid TLS record length"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ReadSplitClientHello(bytes.NewReader(tt.data))

			if got := diagnostic.Message(err); got != tt.want {
				t.Fatalf("unexpected error: %q; want %q", got, tt.want)
			}
		})
	}
}

func TestClientHelloSizeLimit(t *testing.T) {
	record := make([]byte, recordHeaderSize+maxRecordPayload)

	record[0] = 22
	record[1] = 3
	record[2] = 1

	binary.BigEndian.PutUint16(record[3:5], maxRecordPayload)

	// Declare a ClientHello larger than the allowed buffer.
	copy(record[5:9], []byte{1, 0xff, 0xff, 0xff})

	data := bytes.Repeat(
		record,
		maxClientHelloSize/len(record)+1,
	)

	_, _, err := ReadSplitClientHello(bytes.NewReader(data))

	if got := diagnostic.Message(err); got != "ClientHello exceeds size limit" {
		t.Fatalf("unexpected error: %q", got)
	}
}
