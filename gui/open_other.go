//go:build !windows

package main

import "os/exec"

func openPathInShell(p string) error {
	return exec.Command("xdg-open", p).Start()
}
