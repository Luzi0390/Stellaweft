package main

import (
	"log"
	"os"

	"stellaweft/internal/client"
	"stellaweft/internal/shared"
)

type data = shared.Data

const version = shared.Version

func main() {
	if err := client.Run(os.Args[1:], programName, serverUsage, runServer); err != nil {
		log.Fatal(err)
	}
}
