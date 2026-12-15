//go:build windows

package main

import "os/exec"

func openPathInShell(p string) error {
	return exec.Command("explorer.exe", p).Start()
}
