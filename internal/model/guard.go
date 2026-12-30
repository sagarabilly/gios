package model

import (
	"fmt"
	"path"
	"runtime"
	"strings"
)

// Guard runs one part of the program and hands on its error. A slip in it, such
// as reading past the end of a list, becomes an error too, which says where it
// happened. Without this, one of them would end the whole program.
func Guard(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v, in %s", p, slipped())
		}
	}()
	return f()
}

// slipped names the line of GIOS at which a panic began.
func slipped() string {
	pc := make([]uintptr, 64)
	frames := runtime.CallersFrames(pc[:runtime.Callers(3, pc)]) // without this function and its caller
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, "gios/") {
			return fmt.Sprintf("%s line %d", path.Base(f.File), f.Line)
		}
		if !more {
			return "a place unknown"
		}
	}
}
