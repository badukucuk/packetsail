package splitdns

import "encoding/binary"

// buildPacketResponse creates a DNS reply for a targeted UDP query.
// A nil result indicates that the original packet should be forwarded.
func buildPacketResponse(packet []byte) []byte {
	if len(packet) == 0 {
		return nil
	}

	version := packet[0] >> 4
	var offset int

	switch version {
	case 4:
		if len(packet) < 20 || packet[9] != 17 {
			return nil
		}

		offset = int(packet[0]&0x0f) * 4

		// Skip fragmented IPv4 packets.
		if offset < 20 ||
			binary.BigEndian.Uint16(packet[6:8])&0x3fff != 0 ||
			int(binary.BigEndian.Uint16(packet[2:4])) != len(packet) {
			return nil
		}

	case 6:
		// Handle IPv6 packets containing UDP directly.
		if len(packet) < 40 || packet[6] != 17 ||
			int(binary.BigEndian.Uint16(packet[4:6])) != len(packet)-40 {
			return nil
		}

		offset = 40

	default:
		return nil
	}

	if len(packet) < offset+8 {
		return nil
	}

	udp := packet[offset:]

	if binary.BigEndian.Uint16(udp[2:4]) != 53 ||
		int(binary.BigEndian.Uint16(udp[4:6])) != len(udp) {
		return nil
	}

	response, target, err := buildResponse(udp[8:])
	if err != nil || !target {
		return nil
	}

	headerSize := 20
	if version == 6 {
		headerSize = 40
	}

	reply := make([]byte, headerSize+8+len(response))

	// Build the IP header and reverse the source and destination.
	if version == 4 {
		reply[0] = 0x45
		binary.BigEndian.PutUint16(reply[2:4], uint16(len(reply)))
		reply[8] = 64
		reply[9] = 17

		copy(reply[12:16], packet[16:20])
		copy(reply[16:20], packet[12:16])
	} else {
		reply[0] = 0x60
		binary.BigEndian.PutUint16(reply[4:6], uint16(len(reply)-40))
		reply[6] = 17
		reply[7] = 64

		copy(reply[8:24], packet[24:40])
		copy(reply[24:40], packet[8:24])
	}

	// Reverse UDP ports and append the DNS response.
	udpReply := reply[headerSize:]

	copy(udpReply[:2], udp[2:4])
	copy(udpReply[2:4], udp[:2])
	binary.BigEndian.PutUint16(udpReply[4:6], uint16(len(udpReply)))

	copy(udpReply[8:], response)

	return reply
}
