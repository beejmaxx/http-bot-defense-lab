package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/beejmaxx/http-bot-defense-lab/internal/operations"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8082", "HTTP listen address")
	flag.Parse()
	dashboard, err := operations.NewDashboard()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("anti-abuse operations simulator listening on http://%s", *address)
	server := &http.Server{Addr: *address, Handler: dashboard.Handler(), ReadHeaderTimeout: 5_000_000_000}
	log.Fatal(server.ListenAndServe())
}
