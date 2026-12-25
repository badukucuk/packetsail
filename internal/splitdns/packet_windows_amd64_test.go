package splitdns

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestBuildPacketResponse(t *testing.T) {
	tests := []struct {
		name        string
		domain      string
		source      string
		destination string
		target      bool
	}{
		{"IPv4 target", "discord.com.", "192.0.2.1", "192.0.2.2", true},
		{"IPv6 target", "discord.com.", "2001:db8::1", "2001:db8::2", true},
		{"unrelated", "example.com.", "192.0.2.1", "192.0.2.2", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, err := dnsmessage.NewName(tt.domain)
			if err != nil {
				t.Fatal(err)
			}

			query := dnsmessage.Message{
				Questions: []dnsmessage.Question{
					{
						Name:  name,
						Type:  dnsmessage.TypeA,
						Class: dnsmessage.ClassINET,
					},
				},
			}

			payload, err := query.Pack()
			if err != nil {
				t.Fatal(err)
			}

			source := netip.MustParseAddr(tt.source).AsSlice()
			destination := netip.MustParseAddr(tt.destination).AsSlice()

			headerSize := 20
			addressOffset := 12

			if len(source) == 16 {
				headerSize = 40
				addressOffset = 8
			}

			// Construct an IPv4 or IPv6 UDP DNS query.
			packet := make([]byte, headerSize+8+len(payload))

			if headerSize == 20 {
				packet[0] = 0x45
				packet[9] = 17

				binary.BigEndian.PutUint16(
					packet[2:4], uint16(len(packet)),
				)
			} else {
				packet[0] = 0x60
				packet[6] = 17

				binary.BigEndian.PutUint16(
					packet[4:6], uint16(len(packet)-40),
				)
			}

			copy(packet[addressOffset:], source)
			copy(packet[addressOffset+len(source):], destination)

			udp := packet[headerSize:]

			binary.BigEndian.PutUint16(udp[:2], 50000)
			binary.BigEndian.PutUint16(udp[2:4], 53)
			binary.BigEndian.PutUint16(udp[4:6], uint16(len(udp)))

			copy(udp[8:], payload)

			reply := buildPacketResponse(packet)

			if !tt.target {
				if reply != nil {
					t.Fatal("unrelated query should not be redirected")
				}
				return
			}

			if len(reply) < headerSize+8 {
				t.Fatal("missing DNS reply")
			}

			if !bytes.Equal(
				reply[addressOffset:addressOffset+len(source)],
				destination,
			) || !bytes.Equal(
				reply[addressOffset+len(source):addressOffset+2*len(source)],
				source,
			) {
				t.Fatal("incorrect IP addresses")
			}

			udpReply := reply[headerSize:]

			if binary.BigEndian.Uint16(udpReply[:2]) != 53 ||
				binary.BigEndian.Uint16(udpReply[2:4]) != 50000 {
				t.Fatal("incorrect UDP ports")
			}

			if int(binary.BigEndian.Uint16(udpReply[4:6])) != len(udpReply) {
				t.Fatal("incorrect UDP length")
			}
		})
	}
}
