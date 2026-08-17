package main

import (
	"flag"
	"log"
	"net/http"

	"vpn-system/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "", "path to sqlite db file (empty = JSON file storage)")
	flag.Parse()

	s := server.NewServerWithDB(*dbPath)
	api := server.NewAPI(s)

	if _, err := s.CreateUser("admin"); err != nil {
		log.Printf("seed user: %v", err)
	}
	if _, err := s.CreateUser("ops"); err != nil {
		log.Printf("seed user: %v", err)
	}

	log.Printf("VPN controller listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, api))
}
