package main

import (
	"log"
	"os"

	"stellaweft/internal/client"
)

func main() {
	if err := client.Run(os.Args[1:], "stellaweft-client", "", nil); err != nil {
		log.Fatal(err)
	}
}
