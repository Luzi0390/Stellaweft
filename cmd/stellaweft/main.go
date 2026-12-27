package main

import (
	"log"
	"os"

	"stellaweft/internal/client"
	"stellaweft/internal/server"
)

func main() {
	if err := client.Run(os.Args[1:], "stellaweft", server.Usage, server.Run); err != nil {
		log.Fatal(err)
	}
}
