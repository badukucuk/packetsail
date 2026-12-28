package tls

import (
	"encoding/binary"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

const (
	recordHeaderSize = 5
	maxRecordPayload = 1 << 14
)

// SplitRecord splits a plaintext TLS handshake record at the given
// payload offset, preserving the original handshake content.
func SplitRecord(record []byte, offset int) ([]byte, []byte, error) {
	// Content type 22 identifies a TLS handshake record.
	if len(record) < recordHeaderSize || record[0] != 22 {
		return nil, nil, diagnostic.New("invalid TLS handshake record")
	}

	length := int(binary.BigEndian.Uint16(record[3:5]))

	if length > maxRecordPayload || len(record) != recordHeaderSize+length {
		return nil, nil, diagnostic.New("invalid TLS record length")
	}

	if offset <= 0 || offset >= length {
		return nil, nil, diagnostic.New("invalid split offset")
	}

	payload := record[recordHeaderSize:]

	first := make([]byte, recordHeaderSize+offset)
	second := make([]byte, recordHeaderSize+length-offset)

	// Preserve the original content type and record version.
	copy(first, record[:recordHeaderSize])
	copy(second, record[:recordHeaderSize])

	// Set the payload length of each new record.
	binary.BigEndian.PutUint16(first[3:5], uint16(offset))
	binary.BigEndian.PutUint16(second[3:5], uint16(length-offset))

	copy(first[recordHeaderSize:], payload[:offset])
	copy(second[recordHeaderSize:], payload[offset:])

	return first, second, nil
}
