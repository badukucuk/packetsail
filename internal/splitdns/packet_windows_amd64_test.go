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
				Header: dnsmessage.Header{ID: 1234},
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

			var response dnsmessage.Message

			if err := response.Unpack(udpReply[8:]); err != nil {
				t.Fatal(err)
			}

			if !response.Response || response.ID != query.ID || response.RCode != dnsmessage.RCodeSuccess {
				t.Fatal("unexpected DNS response")
			}

			// Modify copies to preserve the original packet.
			changeByte := func(offset int, value byte) []byte {
				modified := bytes.Clone(packet)
				modified[offset] = value
				return modified
			}

			type packetCase struct {
				name   string
				packet []byte
			}

			invalid := []packetCase{
				{"empty packet", nil},
				{"truncated IP header", packet[:headerSize-1]},
				{"truncated packet", packet[:len(packet)-1]},
				{"unsupported IP version", changeByte(0, 0x70)},
				{"non-DNS port", changeByte(headerSize+3, 54)},
				{"invalid UDP length", changeByte(headerSize+5, 0)},
			}

			if headerSize == 20 {
				invalid = append(invalid,
					packetCase{"TCP packet", changeByte(9, 6)},
					packetCase{"fragmented IPv4", changeByte(6, 0x20)},
					packetCase{"invalid IPv4 header length", changeByte(0, 0x44)},
				)
			} else {
				invalid = append(invalid,
					packetCase{"TCP packet", changeByte(6, 6)},
					packetCase{"IPv6 fragment header", changeByte(6, 44)},
				)
			}

			for _, tc := range invalid {
				t.Run(tc.name, func(t *testing.T) {
					if buildPacketResponse(tc.packet) != nil {
						t.Fatal("unsupported packet should not be redirected")
					}
				})
			}
		})
	}
}
