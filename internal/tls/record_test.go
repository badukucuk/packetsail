package tls

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSplitRecord(t *testing.T) {
	extensions := []byte{0, 0, 0, 16, 0, 14, 0, 0, 11}
	extensions = append(extensions, "example.com"...)

	hello := buildClientHello(extensions)

	record := []byte{22, 3, 1, 0, 0}
	binary.BigEndian.PutUint16(record[3:5], uint16(len(hello)))
	record = append(record, hello...)

	name, offset, err := ParseClientHello(hello)
	if err != nil {
		t.Fatal(err)
	}

	// Split inside the SNI hostname.
	split := offset + len(name)/2

	first, second, err := SplitRecord(record, split)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(first[:3], record[:3]) ||
		!bytes.Equal(second[:3], record[:3]) {
		t.Fatal("record type or version changed")
	}

	if int(binary.BigEndian.Uint16(first[3:5])) != len(first)-5 ||
		int(binary.BigEndian.Uint16(second[3:5])) != len(second)-5 {
		t.Fatal("incorrect record lengths")
	}

	if !bytes.Equal(first[5:], hello[:split]) ||
		!bytes.Equal(second[5:], hello[split:]) {
		t.Fatal("handshake content changed")
	}

	for _, offset := range []int{-1, 0, len(hello), len(hello) + 1} {
		if _, _, err := SplitRecord(record, offset); err == nil {
			t.Errorf("expected error for invalid split offset %d", offset)
		}
	}

	invalidRecords := [][]byte{
		record[:4],
		record[:len(record)-1],
		append([]byte{23}, record[1:]...),
	}

	for i, invalid := range invalidRecords {
		if _, _, err := SplitRecord(invalid, split); err == nil {
			t.Errorf("expected error for invalid record %d", i)
		}
	}
}
