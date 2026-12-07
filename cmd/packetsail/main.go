package main

import (
	"log"

	"github.com/badukucuk/packetsail/internal/dns"
	"github.com/badukucuk/packetsail/internal/httpproxy"
)

func main() {
	resolver := dns.NewResolver("https://dns.google/resolve")

	if err := httpproxy.ListenAndServe("127.0.0.1:9877", resolver); err != nil {
		log.Fatal(err)
	}
}
