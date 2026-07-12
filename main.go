package main

import (
	"fmt"
	"os"

	"github.com/AykoSousa/gopherpass/tui"
)

func main() {
	if err := tui.Run(); err != nil {
		fmt.Printf("An error occurred in the TUI: %v", err)
		os.Exit(1)
	}
}
