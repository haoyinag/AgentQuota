//go:build !windows

package main

import "fmt"

type cliConsole struct {
	hasConsole bool
}

func (c *cliConsole) Close() {}

func (c *cliConsole) Print(text string, _ bool) {
	fmt.Println(text)
}

func attachParentConsole() *cliConsole {
	return &cliConsole{hasConsole: true}
}

func notifyLifecycleSummary(title, summary string, hasConsole, silent bool) {
	// Unix CLI always prints to stdout/stderr directly.
}
