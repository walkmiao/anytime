package main

import (
	"log"
	"os"
	"strings"

	passwordmanager "password-manager/app"
)

func main() {
	addr := os.Getenv("KC521B_WEB_ADDR")
	if strings.TrimSpace(addr) == "" {
		addr = ":8080"
	}
	if err := passwordmanager.Start(addr); err != nil {
		log.Fatal(err)
	}
}
