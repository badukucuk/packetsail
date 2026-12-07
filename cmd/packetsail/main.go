package main

import (
	"log"

	"github.com/badukucuk/packetsail/internal/httpproxy"
)

func main() {
	if err := httpproxy.ListenAndServe("127.0.0.1:9877"); err != nil {
		log.Fatal(err)
	}
}
