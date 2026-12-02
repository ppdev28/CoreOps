package main

import (
	"os/user"
	"slices"
	"strconv"
	"testing"
)

func TestTerminalDelegateRefusesRootAndBuildsFixedCommand(t *testing.T) {
	t.Setenv("COREOPS_TERMINAL_USER", "root")
	if _, _, err := terminalCommand(); err == nil {
		t.Fatal("terminal accepted a root target")
	}

	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.Atoi(current.Uid)
	if err != nil || uid < 1000 || uid >= 65534 || !terminalUserPattern.MatchString(current.Username) {
		t.Skip("test process lacks a regular login account")
	}
	t.Setenv("COREOPS_TERMINAL_USER", current.Username)
	cmd, target, err := terminalCommand()
	if err != nil {
		t.Fatal(err)
	}
	if target != current.Username || cmd.Path != "/usr/bin/sudo" ||
		!slices.Equal(cmd.Args[1:6], []string{"-n", "-H", "-u", target, "--"}) || len(cmd.Args) != 7 {
		t.Fatal("unexpected delegated launch", target, cmd.Args)
	}
	if !slices.Equal(cmd.Env, []string{"PATH=/usr/bin:/bin", "TERM=xterm-256color"}) {
		t.Fatal("unexpected launcher environment")
	}
}
