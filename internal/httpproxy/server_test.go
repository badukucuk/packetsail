package httpproxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandleRequest(t *testing.T) {
	tests := []struct {
		name   string
		method string
		host   string
		want   int
	}{
		{"unsupported method", http.MethodGet, "example.com", 405},
		{"missing port", http.MethodConnect, "example.com", 400},
		{"empty host", http.MethodConnect, ":443", 400},
		{"empty port", http.MethodConnect, "example.com:", 400},
		{"empty destination", http.MethodConnect, "", 400},
		{"invalid port", http.MethodConnect, "example.com:abc", 400},
		{"negative port", http.MethodConnect, "example.com:-1", 400},
		{"signed port", http.MethodConnect, "example.com:+443", 400},
		{"zero port", http.MethodConnect, "example.com:0", 400},
		{"out of range port", http.MethodConnect, "example.com:65536", 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, "/", nil)
			request.Host = tt.host

			response := httptest.NewRecorder()

			handleRequest(response, request, nil)

			if response.Code != tt.want {
				t.Errorf("status = %d, want %d", response.Code, tt.want)
			}
		})
	}
}

func TestRelayHalfClose(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	client, err := net.DialTimeout("tcp4", listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	deadline := time.Now().Add(5 * time.Second)

	if err := client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}

	if err := server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}

	relay(client, strings.NewReader("request"), server)

	request, err := io.ReadAll(server)
	if err != nil {
		t.Fatal(err)
	}

	if string(request) != "request" {
		t.Fatalf("request = %q, want %q", request, "request")
	}

	if _, err := server.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}

	response := make([]byte, len("response"))

	if _, err := io.ReadFull(client, response); err != nil {
		t.Fatal(err)
	}

	if string(response) != "response" {
		t.Fatalf("response = %q, want %q", response, "response")
	}
}
