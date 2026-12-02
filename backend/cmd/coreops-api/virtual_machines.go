package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type VirtualMachine struct {
	Name             string `json:"name"`
	Connection       string `json:"connection"`
	State            string `json:"state"`
	ActionsAvailable bool   `json:"actionsAvailable"`
}

type VirtualMachineActionResponse struct {
	OK     bool   `json:"ok"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

const libvirtSystemURI = "qemu:///system"

func collectVirtualMachines(ctx context.Context) ([]VirtualMachine, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	output, err := virsh(commandCtx, "--readonly", "list", "--all", "--name")
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("libvirt read-only inventory is unavailable: %s", message)
	}

	lines := strings.Split(string(output), "\n")
	machines := make([]VirtualMachine, 0, len(lines))
	for _, line := range lines {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}

		state, err := virtualMachineState(commandCtx, name)
		if err != nil {
			state = "unknown"
		}
		machines = append(machines, VirtualMachine{
			Name:       name,
			Connection: "System",
			State:      state,
		})
	}

	if len(machines) > 0 && commandCtx.Err() == nil {
		probe, cancel := context.WithTimeout(commandCtx, 2*time.Second)
		defer cancel()
		_, err := virsh(probe, "", "uri")
		for index := range machines {
			machines[index].ActionsAvailable = err == nil
		}
	}
	return machines, nil
}

func virsh(ctx context.Context, mode string, arguments ...string) ([]byte, error) {
	args := []string{"--connect", libvirtSystemURI}
	if mode != "" {
		args = append(args, mode)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/virsh", append(args, arguments...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "LANG=C"}
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

func virtualMachineState(ctx context.Context, name string) (string, error) {
	output, err := virsh(ctx, "--readonly", "domstate", "--domain", name)
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("unable to read virtual machine %q state: %s", name, message)
	}
	state := strings.TrimSpace(string(output))
	if state == "" {
		return "unknown", nil
	}
	return state, nil
}

func virtualMachineAction(ctx context.Context, name, action string) error {
	if strings.TrimSpace(name) == "" || len(name) > 255 || strings.ContainsAny(name, "\x00\r\n") {
		return fmt.Errorf("virtual machine name is required")
	}

	var command string
	switch action {
	case "start":
		command = "start"
	case "shutdown":
		command = "shutdown"
	default:
		return fmt.Errorf("unsupported virtual machine action %q", action)
	}

	commandCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	output, err := virsh(commandCtx, "", command, "--domain", name)
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("unable to %s virtual machine %q: %s", command, name, message)
	}
	return nil
}
