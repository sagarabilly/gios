// Command aero packs the public route tables into the file that ships inside
// GIOS. Download the archive named by aero.Archive first, then:
//
//	go run ./tools/aero standing-data.tar.gz internal/aero/aero.bin.gz
package main

import (
	"fmt"
	"os"
	"time"

	"gios/internal/aero"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Println("usage: aero archive.tar.gz output.bin.gz")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func run(from, to string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	t, err := aero.Build(f)
	if err != nil {
		return err
	}
	b, err := t.Pack()
	if err != nil {
		return err
	}
	fmt.Printf("%d call signs, %d routes, %d airports, %d airlines of %s: %.1f MB\n", t.Len(), len(t.Ends), len(t.Airports), len(t.Airlines), time.Unix(t.Built, 0).UTC().Format(time.DateOnly), float64(len(b))/1e6)
	return os.WriteFile(to, b, 0o644)
}
