package main

import (
	"os"

	"github.com/Harris-Technology-Consulting/ht-stack/internal/hts"
)

func main() {
	os.Exit(hts.Main(os.Args[1:]))
}
