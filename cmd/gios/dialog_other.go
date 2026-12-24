//go:build !windows

package main

func complain(string) {} // the console already shows the error
