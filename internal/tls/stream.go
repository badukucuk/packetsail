package tls

import (
	"encoding/binary"
	"io"
	"slices"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

// Limit the buffered ClientHello data to prevent excessive memory usage.
const maxClientHelloSize = 256 * 1024

// ReadSplitClientHello reads the initial TLS handshake and splits
// its records inside the SNI hostname.
func ReadSplitClientHello(r io.Reader) (string, [][]byte, error) {
	var records [][]byte
	var hello []byte
	totalSize := 0

	for {
		header := make([]byte, recordHeaderSize)

		if _, err := io.ReadFull(r, header); err != nil {
			return "", nil, err
		}

		if header[0] != 22 {
			return "", nil, diagnostic.New("expected TLS handshake record")
		}

		length := int(binary.BigEndian.Uint16(header[3:5]))
		if length == 0 || length > maxRecordPayload {
			return "", nil, diagnostic.New("invalid TLS record length")
		}

		totalSize += recordHeaderSize + length
		if totalSize > maxClientHelloSize {
			return "", nil, diagnostic.New("ClientHello exceeds size limit")
		}

		record := make([]byte, recordHeaderSize+length)
		copy(record, header)

		// Read the entire record, regardless of TCP read boundaries.
		if _, err := io.ReadFull(r, record[recordHeaderSize:]); err != nil {
			return "", nil, err
		}

		records = append(records, record)
		hello = append(hello, record[recordHeaderSize:]...)

		if len(hello) < 4 {
			continue
		}

		if hello[0] != 1 {
			return "", nil, diagnostic.New("expected ClientHello message")
		}

		messageLength := 4 + (int(hello[1])<<16 |
			int(hello[2])<<8 |
			int(hello[3]))

		if len(hello) >= messageLength {
			break
		}
	}

	name, offset, err := ParseClientHello(hello)
	if err != nil {
		return "", nil, err
	}

	// Split immediately after the first byte of the SNI hostname.
	split := offset + 1

	for i, record := range records {
		length := len(record) - recordHeaderSize

		// No additional splitting is needed at an existing boundary.
		if split == length {
			return name, records, nil
		}

		if split < length {
			first, second, err := SplitRecord(record, split)
			if err != nil {
				return "", nil, err
			}

			records[i] = first
			records = slices.Insert(records, i+1, second)

			return name, records, nil
		}

		split -= length
	}

	return "", nil, diagnostic.New("invalid ClientHello split position")
}
