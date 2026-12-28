package tls

import (
	"encoding/binary"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

var errInvalidClientHello = diagnostic.New("invalid or incomplete ClientHello")

// ParseClientHello returns the server name and its byte offset
// within a complete TLS ClientHello handshake message.
func ParseClientHello(data []byte) (string, int, error) {
	// The handshake header contains a 1-byte type and a 3-byte length.
	if len(data) < 4 || data[0] != 1 {
		return "", 0, errInvalidClientHello
	}

	length := int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if length < 34 || length > len(data)-4 {
		return "", 0, errInvalidClientHello
	}

	data = data[:4+length]

	// Skip the handshake header, legacy version and random.
	pos := 4 + 2 + 32

	// Skip session ID.
	if sessionID, ok := readVector(data, &pos, 1); !ok || len(sessionID) > 32 {
		return "", 0, errInvalidClientHello
	}

	// Skip cipher suites.
	if suites, ok := readVector(data, &pos, 2); !ok ||
		len(suites) < 2 || len(suites)%2 != 0 {
		return "", 0, errInvalidClientHello
	}

	// Skip compression methods.
	if methods, ok := readVector(data, &pos, 1); !ok || len(methods) == 0 {
		return "", 0, errInvalidClientHello
	}

	if pos == len(data) {
		return "", 0, diagnostic.New("SNI not found")
	}

	extensions, ok := readVector(data, &pos, 2)
	if !ok || pos != len(data) {
		return "", 0, errInvalidClientHello
	}

	extensionsOffset := pos - len(extensions)

	for i := 0; i < len(extensions); {
		if len(extensions)-i < 2 {
			return "", 0, errInvalidClientHello
		}

		extensionType := binary.BigEndian.Uint16(extensions[i:])
		i += 2

		extension, ok := readVector(extensions, &i, 2)
		if !ok {
			return "", 0, errInvalidClientHello
		}

		// Extension type 0 identifies the SNI extension.
		if extensionType != 0 {
			continue
		}

		j := 0
		names, ok := readVector(extension, &j, 2)
		if !ok || j != len(extension) || len(names) < 3 || names[0] != 0 {
			return "", 0, errInvalidClientHello
		}

		// Name type 0 identifies a hostname.
		namePos := 1
		name, ok := readVector(names, &namePos, 2)
		if !ok || len(name) == 0 || namePos != len(names) {
			return "", 0, errInvalidClientHello
		}

		// Skip the name list length, name type and hostname length.
		offset := extensionsOffset + i - len(extension) + 2 + 1 + 2

		return string(name), offset, nil
	}

	return "", 0, diagnostic.New("SNI not found")
}

// readVector reads a TLS length-prefixed field and advances the offset.
func readVector(data []byte, pos *int, width int) ([]byte, bool) {
	if len(data)-*pos < width {
		return nil, false
	}

	length := int(data[*pos])
	if width == 2 {
		length = int(binary.BigEndian.Uint16(data[*pos:]))
	}

	*pos += width

	if length > len(data)-*pos {
		return nil, false
	}

	value := data[*pos : *pos+length]
	*pos += length

	return value, true
}
