package tlsfrag

import (
	"encoding/binary"
	"fmt"
)

const (
	recordHeaderSize = 5
	maxPlaintextSize = 1 << 14
)

func clientHelloPayload(record []byte) ([]byte, error) {
	if len(record) < recordHeaderSize+4 {
		return nil, fmt.Errorf("incomplete ClientHello record")
	}

	if record[0] != 0x16 {
		return nil, fmt.Errorf("expected TLS handshake record")
	}

	if record[1] != 0x03 || (record[2] != 0x01 && record[2] != 0x03) {
		return nil, fmt.Errorf("unsupported TLS record version")
	}

	length := int(binary.BigEndian.Uint16(record[3:5]))

	if length > maxPlaintextSize || length != len(record)-recordHeaderSize {
		return nil, fmt.Errorf("invalid TLS record length")
	}

	payload := record[recordHeaderSize:]

	if payload[0] != 0x01 {
		return nil, fmt.Errorf("expected ClientHello")
	}

	handshakeLength := int(payload[1])<<16 | int(payload[2])<<8 | int(payload[3])

	if handshakeLength != len(payload)-4 {
		return nil, fmt.Errorf("invalid ClientHello length")
	}

	return payload, nil
}

// SplitRecord splits a plaintext ClientHello into two TLS records.
func splitRecord(record []byte, splitAt int) ([]byte, error) {
	payload, err := clientHelloPayload(record)
	if err != nil {
		return nil, err
	}

	if splitAt <= 0 || splitAt >= len(payload) {
		return nil, fmt.Errorf("invalid split position")
	}

	result := make([]byte, len(record)+recordHeaderSize)

	copy(result[:5], record[:5])
	binary.BigEndian.PutUint16(result[3:5], uint16(splitAt))
	copy(result[5:5+splitAt], payload[:splitAt])

	secondStart := recordHeaderSize + splitAt

	copy(result[secondStart:secondStart+5], record[:5])
	binary.BigEndian.PutUint16(
		result[secondStart+3:secondStart+5],
		uint16(len(payload)-splitAt),
	)

	copy(result[secondStart+5:], payload[splitAt:])

	return result, nil
}

type wireReader struct {
	data   []byte
	offset int
}

func (r *wireReader) read(size int) ([]byte, error) {
	if size < 0 || size > len(r.data)-r.offset {
		return nil, fmt.Errorf("incomplete TLS field")
	}

	value := r.data[r.offset : r.offset+size]
	r.offset += size

	return value, nil
}

func (r *wireReader) vector(lengthBytes int) ([]byte, int, error) {
	prefix, err := r.read(lengthBytes)
	if err != nil {
		return nil, 0, err
	}

	var length int

	switch lengthBytes {
	case 1:
		length = int(prefix[0])
	case 2:
		length = int(binary.BigEndian.Uint16(prefix))
	default:
		return nil, 0, fmt.Errorf("invalid TLS length field size")
	}

	start := r.offset

	value, err := r.read(length)
	if err != nil {
		return nil, 0, err
	}

	return value, start, nil
}

// FindServerName returns the SNI hostname and its record-relative offset.
func findServerName(record []byte) (string, int, error) {
	payload, err := clientHelloPayload(record)
	if err != nil {
		return "", 0, err
	}

	reader := wireReader{data: payload[4:]}

	// Legacy version and random.
	if _, err := reader.read(34); err != nil {
		return "", 0, err
	}

	// Session ID.
	if _, _, err := reader.vector(1); err != nil {
		return "", 0, err
	}

	cipherSuites, _, err := reader.vector(2)
	if err != nil {
		return "", 0, err
	}

	if len(cipherSuites) < 2 || len(cipherSuites)%2 != 0 {
		return "", 0, fmt.Errorf("invalid cipher suites")
	}

	compression, _, err := reader.vector(1)
	if err != nil {
		return "", 0, err
	}

	if len(compression) == 0 {
		return "", 0, fmt.Errorf("empty compression methods")
	}

	extensions, extensionsStart, err := reader.vector(2)
	if err != nil {
		return "", 0, err
	}

	if reader.offset != len(reader.data) {
		return "", 0, fmt.Errorf("trailing ClientHello data")
	}

	extReader := wireReader{data: extensions}

	for extReader.offset < len(extensions) {
		kind, err := extReader.read(2)
		if err != nil {
			return "", 0, err
		}

		extension, extensionStart, err := extReader.vector(2)
		if err != nil {
			return "", 0, err
		}

		if binary.BigEndian.Uint16(kind) != 0 {
			continue
		}

		sniReader := wireReader{data: extension}

		names, namesStart, err := sniReader.vector(2)
		if err != nil {
			return "", 0, err
		}

		if sniReader.offset != len(extension) {
			return "", 0, fmt.Errorf("invalid server_name extension")
		}

		nameReader := wireReader{data: names}

		nameType, err := nameReader.read(1)
		if err != nil {
			return "", 0, err
		}

		if nameType[0] != 0 {
			return "", 0, fmt.Errorf("unsupported server name type")
		}

		hostname, hostnameStart, err := nameReader.vector(2)
		if err != nil {
			return "", 0, err
		}

		if len(hostname) == 0 ||
			nameReader.offset != len(names) {
			return "", 0, fmt.Errorf("invalid server name")
		}

		offset := recordHeaderSize + 4 +
			extensionsStart + extensionStart +
			namesStart + hostnameStart

		return string(hostname), offset, nil
	}

	return "", 0, fmt.Errorf("ClientHello has no server_name extension")
}
