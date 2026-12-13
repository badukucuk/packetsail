package tlsfrag

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func makeTestClientHello(hostname string) []byte {
	name := []byte(hostname)

	serverName := []byte{0x00, 0x00, 0x00}
	binary.BigEndian.PutUint16(serverName[1:3], uint16(len(name)))
	serverName = append(serverName, name...)

	nameList := make([]byte, 2)
	binary.BigEndian.PutUint16(nameList, uint16(len(serverName)))
	nameList = append(nameList, serverName...)

	extension := []byte{0x00, 0x00, 0x00, 0x00}
	binary.BigEndian.PutUint16(extension[2:4], uint16(len(nameList)))
	extension = append(extension, nameList...)

	body := make([]byte, 34)
	body[0], body[1] = 0x03, 0x03

	body = append(body,
		0x00,
		0x00, 0x02, 0x13, 0x01,
		0x01, 0x00,
	)

	extensionsLength := make([]byte, 2)
	binary.BigEndian.PutUint16(extensionsLength, uint16(len(extension)))
	body = append(body, extensionsLength...)
	body = append(body, extension...)

	handshake := []byte{
		0x01,
		byte(len(body) >> 16),
		byte(len(body) >> 8),
		byte(len(body)),
	}

	handshake = append(handshake, body...)

	record := []byte{0x16, 0x03, 0x03, 0x00, 0x00}
	binary.BigEndian.PutUint16(record[3:5], uint16(len(handshake)))

	return append(record, handshake...)
}

func TestFindServerName(t *testing.T) {
	record := makeTestClientHello("example.com")

	hostname, offset, err := findServerName(record)
	if err != nil {
		t.Fatal(err)
	}

	if hostname != "example.com" {
		t.Fatalf("unexpected hostname: %q", hostname)
	}

	if offset < 0 || offset+len(hostname) > len(record) {
		t.Fatalf("invalid hostname offset: %d", offset)
	}

	if string(record[offset:offset+len(hostname)]) != hostname {
		t.Fatal("incorrect hostname offset")
	}
}

func TestSplitRecord(t *testing.T) {
	record := makeTestClientHello("example.com")

	const splitAt = 4

	result, err := splitRecord(record, splitAt)
	if err != nil {
		t.Fatal(err)
	}

	firstLength := int(binary.BigEndian.Uint16(result[3:5]))
	secondStart := recordHeaderSize + firstLength

	secondLength := int(binary.BigEndian.Uint16(
		result[secondStart+3 : secondStart+5],
	))

	if firstLength != splitAt {
		t.Fatal("incorrect first record length")
	}

	if secondStart+recordHeaderSize+secondLength != len(result) {
		t.Fatal("incorrect second record length")
	}

	if !bytes.Equal(result[:3], record[:3]) || !bytes.Equal(result[secondStart:secondStart+3], record[:3]) {
		t.Fatal("record type or version changed")
	}

	reconstructed := append([]byte{}, result[5:secondStart]...)
	reconstructed = append(reconstructed, result[secondStart+5:]...)

	if !bytes.Equal(reconstructed, record[5:]) {
		t.Fatal("ClientHello payload changed")
	}
}

func TestSplitRecordInvalidInput(t *testing.T) {
	record := makeTestClientHello("example.com")

	tests := []struct {
		name    string
		record  []byte
		splitAt int
	}{
		{"incomplete header", record[:3], 1},
		{"incomplete payload", record[:len(record)-1], 1},
		{"zero split", record, 0},
		{"out of range split", record, len(record)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := splitRecord(tt.record, tt.splitAt); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestWireReaderRead(t *testing.T) {
	tests := []struct {
		name       string
		size       int
		want       []byte
		wantOffset int
		wantErr    bool
	}{
		{"one byte", 1, []byte{20}, 2, false},
		{"exact remaining", 2, []byte{20, 30}, 3, false},
		{"zero size", 0, nil, 1, false},
		{"negative size", -1, nil, 1, true},
		{"beyond remaining", 3, nil, 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := wireReader{
				data:   []byte{10, 20, 30},
				offset: 1,
			}

			got, err := reader.read(tt.size)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if !bytes.Equal(got, tt.want) {
				t.Errorf("data = %v, want %v", got, tt.want)
			}

			if reader.offset != tt.wantOffset {
				t.Errorf("offset = %d, want %d",
					reader.offset, tt.wantOffset)
			}
		})
	}
}
