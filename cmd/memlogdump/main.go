package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"
)

// memlogdump prints uncompressed JSONL from a concatenated gzip file
// produced by libs/log.MemLogger.FlushToFile.
// Usage: memlogdump <path-to.gz> > out.jsonl
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: memlogdump <path.gz|->")
		os.Exit(2)
	}
	path := os.Args[1]
	var r io.ReadCloser
	var err error
	if path == "-" {
		r = os.Stdin
	} else {
		f, e := os.Open(path)
		if e != nil {
			fmt.Fprintln(os.Stderr, "open:", e)
			os.Exit(1)
		}
		r = f
		defer f.Close()
	}

	zr, err := gzip.NewReader(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gzip reader:", err)
		os.Exit(1)
	}
	defer zr.Close()

	zr.Multistream(true)
	if _, err := io.Copy(os.Stdout, zr); err != nil {
		fmt.Fprintln(os.Stderr, "decompress:", err)
		os.Exit(1)
	}
}
