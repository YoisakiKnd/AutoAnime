// Compress the embedded WASM with the pinned Go toolchain, not a host-specific
// gzip implementation. Leave the filename and timestamp empty for repeat builds.
package main

import (
	"compress/gzip"
	"io"
	"log"
	"os"
)

func main() {
	w, err := gzip.NewWriterLevel(os.Stdout, gzip.BestCompression)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := io.Copy(w, os.Stdin); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}
}
