package tlsfrag

import (
	"bytes"
	"encoding/binary"
	"io"
)

// ForwardInitialRecord processes the initial ClientHello record.
func ForwardInitialRecord(dst io.Writer, src io.Reader) error {
	var header [recordHeaderSize]byte

	if _, err := io.ReadFull(src, header[:1]); err != nil {
		if err == io.EOF {
			return nil
		}

		return err
	}

	if header[0] != 0x16 {
		_, err := io.Copy(dst, bytes.NewReader(header[:1]))
		return err
	}

	if _, err := io.ReadFull(src, header[1:]); err != nil {
		return err
	}

	length := int(binary.BigEndian.Uint16(header[3:5]))

	if header[1] != 0x03 || (header[2] != 0x01 && header[2] != 0x03) || length < 4 || length > maxPlaintextSize {
		_, err := io.Copy(dst, bytes.NewReader(header[:]))
		return err
	}

	record := make([]byte, recordHeaderSize+length)
	copy(record, header[:])

	if _, err := io.ReadFull(src, record[recordHeaderSize:]); err != nil {
		return err
	}

	_, offset, err := findServerName(record)
	if err != nil {
		_, err := io.Copy(dst, bytes.NewReader(record))
		return err
	}

	splitAt := offset - recordHeaderSize + 1

	fragmented, err := splitRecord(record, splitAt)
	if err != nil {
		_, err := io.Copy(dst, bytes.NewReader(record))
		return err
	}

	if _, err := io.Copy(dst, bytes.NewReader(fragmented[:2])); err != nil {
		return err
	}

	_, err = io.Copy(dst, bytes.NewReader(fragmented[2:]))
	return err
}
