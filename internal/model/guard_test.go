package model

import (
	"errors"
	"regexp"
	"testing"
)

func TestGuard(t *testing.T) {
	if err := Guard(func() error { return nil }); err != nil {
		t.Errorf("all went well, and yet: %v", err)
	}
	own := errors.New("its own")
	if err := Guard(func() error { return own }); err != own {
		t.Errorf("got %v", err)
	}
	list := []*Event{nil}
	for want, f := range map[string]func() error{
		`^runtime error: invalid memory address or nil pointer dereference, in guard_test.go line \d+$`: func() error { return errors.New(list[0].Title) },
		`^runtime error: index out of range \[1\] with length 1, in guard_test.go line \d+$`:            func() error { return errors.New(list[len(list)].Title) },
		`^odd, in guard_test.go line \d+$`: func() error { panic("odd") },
	} {
		if err := Guard(f); err == nil || !regexp.MustCompile(want).MatchString(err.Error()) {
			t.Errorf("got %v", err)
		}
	}
}
