package splitdns

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestBuildResponse(t *testing.T) {
	tests := []struct {
		name    string
		typ     dnsmessage.Type
		class   dnsmessage.Class
		rcode   dnsmessage.RCode
		answers int
		target  bool
	}{
		{"discord.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeSuccess, 1, true},
		{"updates.discord.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeSuccess, 1, true},
		{"DISCORD.COM.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeSuccess, 1, true},
		{"cdn.discordapp.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeSuccess, 1, true},
		{"discord.com.", dnsmessage.TypeAAAA, dnsmessage.ClassINET, dnsmessage.RCodeSuccess, 0, true},
		{"example.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeRefused, 0, false},
		{"notdiscord.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeRefused, 0, false},
		{"discord.com.example.com.", dnsmessage.TypeA, dnsmessage.ClassINET, dnsmessage.RCodeRefused, 0, false},
		{"discord.com.", dnsmessage.TypeA, dnsmessage.ClassCHAOS, dnsmessage.RCodeRefused, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/"+tt.typ.String()+"/"+tt.class.String(), func(t *testing.T) {
			name, err := dnsmessage.NewName(tt.name)
			if err != nil {
				t.Fatal(err)
			}

			request := dnsmessage.Message{
				Header: dnsmessage.Header{
					ID:               1234,
					RecursionDesired: true,
				},
				Questions: []dnsmessage.Question{
					{Name: name, Type: tt.typ, Class: tt.class},
				},
			}

			data, err := request.Pack()
			if err != nil {
				t.Fatal(err)
			}

			data, target, err := buildResponse(data)
			if err != nil {
				t.Fatal(err)
			}

			if target != tt.target {
				t.Fatalf("target = %t; want %t", target, tt.target)
			}

			var response dnsmessage.Message
			if err := response.Unpack(data); err != nil {
				t.Fatal(err)
			}

			if !response.Response || response.ID != request.ID ||
				response.RecursionDesired != request.RecursionDesired ||
				len(response.Questions) != 1 ||
				response.Questions[0] != request.Questions[0] {
				t.Fatal("DNS response does not match the request")
			}

			if response.RCode != tt.rcode ||
				len(response.Answers) != tt.answers {
				t.Fatalf("unexpected DNS response: code %v, answers %d",
					response.RCode, len(response.Answers))
			}

			if tt.answers == 1 {
				answer := response.Answers[0]
				record, ok := answer.Body.(*dnsmessage.AResource)

				if !ok || record.A != [4]byte{127, 0, 0, 1} {
					t.Fatal("expected IPv4 loopback address")
				}

				// Avoid retaining the local address after shutdown.
				if answer.Header.TTL != 0 {
					t.Fatal("expected zero TTL")
				}
			}
		})
	}
}

func TestRejectInvalidQuery(t *testing.T) {
	name, err := dnsmessage.NewName("discord.com.")
	if err != nil {
		t.Fatal(err)
	}

	question := dnsmessage.Question{
		Name:  name,
		Type:  dnsmessage.TypeA,
		Class: dnsmessage.ClassINET,
	}

	tests := []struct {
		name    string
		request dnsmessage.Message
	}{
		{"no questions", dnsmessage.Message{}},
		{"multiple questions", dnsmessage.Message{
			Questions: []dnsmessage.Question{question, question},
		}},
		{"response instead of query", dnsmessage.Message{
			Header:    dnsmessage.Header{Response: true},
			Questions: []dnsmessage.Question{question},
		}},
		{"unsupported opcode", dnsmessage.Message{
			Header:    dnsmessage.Header{OpCode: 1},
			Questions: []dnsmessage.Question{question},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := tt.request.Pack()
			if err != nil {
				t.Fatal(err)
			}

			if response, target, err := buildResponse(data); err == nil ||
				target || response != nil {
				t.Fatal("invalid DNS query must not produce a response or be redirected")
			}
		})
	}

	t.Run("truncated message", func(t *testing.T) {
		if response, target, err := buildResponse([]byte{0, 1}); err == nil ||
			target || response != nil {
			t.Fatal("truncated DNS query must be rejected")
		}
	})
}

func TestServe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Use an available local port to avoid conflicts.
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	done := make(chan error, 1)

	go func() {
		done <- Serve(ctx, conn)
	}()

	client, err := net.Dial("udp4", conn.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	// An invalid query must not interrupt the server.
	if _, err := client.Write([]byte{0, 1}); err != nil {
		t.Fatal(err)
	}

	request := dnsmessage.Message{
		Header: dnsmessage.Header{ID: 1234},
		Questions: []dnsmessage.Question{
			{
				Name:  dnsmessage.MustNewName("discord.com."),
				Type:  dnsmessage.TypeA,
				Class: dnsmessage.ClassINET,
			},
		},
	}

	data, err := request.Pack()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Write(data); err != nil {
		t.Fatal(err)
	}

	buffer := make([]byte, 4096)

	n, err := client.Read(buffer)
	if err != nil {
		t.Fatal(err)
	}

	var response dnsmessage.Message
	if err := response.Unpack(buffer[:n]); err != nil {
		t.Fatal(err)
	}

	if !response.Response || response.ID != request.ID ||
		response.RCode != dnsmessage.RCodeSuccess {
		t.Fatal("unexpected DNS response")
	}

	// Cancellation must stop the server and close its socket.
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DNS server did not stop")
	}

	if _, err := conn.WriteTo(data, client.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed socket, got %v", err)
	}
}
