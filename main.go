//go:build cgo

package main

import (
	"log"

	"gpet/internal/gtk4app"
)

func main() {
	if err := gtk4app.Run(); err != nil {
		log.Fatal(err)
	}
}
