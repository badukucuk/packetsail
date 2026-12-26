package splitdns

import (
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestBuildResponse(t *testing.T) {
	tests := []struct {
		name    string
		typ     dnsmessage.Type
		rcode   dnsmessage.RCode
		answers int
	}{
		{"discord.com.", dnsmessage.TypeA, dnsmessage.RCodeSuccess, 1},
		{"updates.discord.com.", dnsmessage.TypeA, dnsmessage.RCodeSuccess, 1},
		{"discord.com.", dnsmessage.TypeAAAA, dnsmessage.RCodeSuccess, 0},
		{"example.com.", dnsmessage.TypeA, dnsmessage.RCodeRefused, 0},
		{"cdn.discordapp.com.", dnsmessage.TypeA, dnsmessage.RCodeSuccess, 1},
	}

	for _, tt := range tests {
		name, err := dnsmessage.NewName(tt.name)
		if err != nil {
			t.Fatal(err)
		}

		request := dnsmessage.Message{
			Questions: []dnsmessage.Question{
				{
					Name:  name,
					Type:  tt.typ,
					Class: dnsmessage.ClassINET,
				},
			},
		}

		data, err := request.Pack()
		if err != nil {
			t.Fatal(err)
		}

		data, _, err = buildResponse(data)
		if err != nil {
			t.Fatal(err)
		}

		var response dnsmessage.Message

		if err := response.Unpack(data); err != nil {
			t.Fatal(err)
		}

		if response.RCode != tt.rcode ||
			len(response.Answers) != tt.answers {
			t.Fatalf("unexpected DNS response for %s", tt.name)
		}

		if tt.answers == 1 {
			record, ok := response.Answers[0].Body.(*dnsmessage.AResource)

			if !ok || record.A != [4]byte{127, 0, 0, 1} {
				t.Fatal("expected IPv4 loopback address")
			}
		}
	}
}
