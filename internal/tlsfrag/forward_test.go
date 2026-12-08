package tlsfrag

import (
	"bytes"
	"io"
	"testing"
)

type recordingWriter struct {
	writes [][]byte
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.writes = append(w.writes, bytes.Clone(p))
	return len(p), nil
}

func TestForwardInitialRecord(t *testing.T) {
	record := makeTestClientHello("example.com")
	remaining := []byte("following data")

	input := append(bytes.Clone(record), remaining...)
	reader := bytes.NewReader(input)

	var writer recordingWriter

	if err := ForwardInitialRecord(&writer, reader); err != nil {
		t.Fatal(err)
	}

	if len(writer.writes) != 2 {
		t.Fatalf("expected 2 writes, got %d", len(writer.writes))
	}

	if len(writer.writes[0]) != 2 {
		t.Fatal("incorrect first write length")
	}

	_, offset, err := findServerName(record)
	if err != nil {
		t.Fatal(err)
	}

	expected, err := splitRecord(
		record,
		offset-recordHeaderSize+1,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(bytes.Join(writer.writes, nil), expected) {
		t.Fatal("unexpected fragmented record")
	}

	unread, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(unread, remaining) {
		t.Fatal("remaining data changed")
	}
}

func TestForwardNonTLS(t *testing.T) {
	input := []byte("non-TLS traffic")

	reader := bytes.NewReader(input)
	var output bytes.Buffer

	if err := ForwardInitialRecord(&output, reader); err != nil {
		t.Fatal(err)
	}

	if _, err := io.Copy(&output, reader); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(output.Bytes(), input) {
		t.Fatal("non-TLS traffic changed")
	}
}
