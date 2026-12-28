package splitdns

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"golang.org/x/net/dns/dnsmessage"
)

// Domains handled by the supplemental DNS resolver.
var domains = []string{
	"discord.com",
	"cdn.discordapp.com",
	"dl.discordapp.net",
	"dl2.discordapp.net",
	"gateway.discord.gg",
}

// Serve listens for DNS queries on a local UDP socket.
func Serve(ctx context.Context, conn net.PacketConn) error {
	defer conn.Close()

	stop := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stop()

	buffer := make([]byte, 4096)

	for {
		n, addr, err := conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return diagnostic.Wrap("receive DNS query", err)
		}

		response, _, err := buildResponse(buffer[:n])
		if err != nil {
			continue
		}

		if _, err := conn.WriteTo(response, addr); err != nil {
			if ctx.Err() != nil {
				return nil
			}
		}
	}
}

func buildResponse(data []byte) ([]byte, bool, error) {
	var request dnsmessage.Message

	if err := request.Unpack(data); err != nil {
		return nil, false, err
	}

	if request.Response || request.OpCode != 0 ||
		len(request.Questions) != 1 {
		return nil, false, errors.New("invalid DNS query")
	}

	question := request.Questions[0]

	response := dnsmessage.Message{
		Header: dnsmessage.Header{
			ID:               request.ID,
			Response:         true,
			RecursionDesired: request.RecursionDesired,
		},
		Questions: request.Questions,
	}

	target := question.Class == dnsmessage.ClassINET &&
		isTargetDomain(question.Name.String())

	if !target {
		response.RCode = dnsmessage.RCodeRefused

		packed, err := response.Pack()
		return packed, false, err
	}

	// Redirect IPv4 connections to the local TLS relay.
	// Other record types return a successful response without records.
	if question.Type == dnsmessage.TypeA {
		response.Answers = []dnsmessage.Resource{
			{
				Header: dnsmessage.ResourceHeader{
					Name:  question.Name,
					Type:  dnsmessage.TypeA,
					Class: dnsmessage.ClassINET,

					// Avoid retaining the local address after shutdown.
					TTL: 0,
				},
				Body: &dnsmessage.AResource{
					A: [4]byte{127, 0, 0, 1},
				},
			},
		}
	}

	packed, err := response.Pack()
	return packed, true, err
}

func isTargetDomain(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, "."))

	for _, domain := range domains {
		if name == domain || strings.HasSuffix(name, "."+domain) {
			return true
		}
	}

	return false
}
