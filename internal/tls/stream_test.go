package tls

import (
	"bytes"
	"encoding/binary"
	"testing"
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

	reader := bytes.NewReader(append(first, second...))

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
