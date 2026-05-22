//go:build linux

package main

import (
	"log"
	"os"
	"strconv"

	"gpet/internal/trayhelper"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: gpet-tray-helper <parent-pid>")
	}
	pid, err := strconv.Atoi(os.Args[1])
	if err != nil || pid <= 0 {
		log.Fatalf("invalid pid: %q", os.Args[1])
	}

	handle := trayhelper.New(pid)
	defer handle.Close()
	handle.Run(pid)
}
