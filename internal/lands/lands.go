// Package lands holds a short profile of every country: how it is governed,
// who lives there, what they speak and believe, and what the land yields. It
// is made by tools/prep-lands.py from the last edition of the CIA's World
// Factbook, which is in the public domain and was closed in February 2026.
package lands

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sync"
)

// Edition is the month the profiles describe.
const Edition = "January 2026"

//go:embed lands.json.gz
var packed []byte

// Packed is the whole list, compressed with gzip.
func Packed() []byte { return packed }

// Land is the part of a profile that the program itself reads.
type Land struct {
	Form    string `json:"form"`
	Capital string `json:"capital"`
	State   string `json:"state"`
	Gov     string `json:"gov"`
}

// All unpacks the list once.
var All = sync.OnceValue(func() map[string]*Land {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	out := map[string]*Land{}
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
})
