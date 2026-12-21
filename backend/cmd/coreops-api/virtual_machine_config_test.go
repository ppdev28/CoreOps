package main

import (
	"context"
	"strings"
	"sync"
	"testing"
)

type fakeConfigLibvirt struct {
	mu    sync.Mutex
	calls []string
	xml   string
	info  string
}

func (f *fakeConfigLibvirt) run(_ context.Context, mode string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.TrimSpace(mode+" "+strings.Join(args, " ")))
	switch args[0] {
	case "dumpxml":
		return []byte(f.xml), nil
	case "dominfo":
		return []byte(f.info), nil
	case "domdisplay":
		return []byte("vnc://127.0.0.1:0\n"), nil
	default:
		return []byte(""), nil
	}
}

const sampleDomainXML = `<domain type='kvm'>
  <name>demo</name>
  <memory unit='KiB'>4194304</memory>
  <currentMemory unit='KiB'>2097152</currentMemory>
  <vcpu placement='static' current='2'>4</vcpu>
  <title>Demo box</title>
  <description>A test VM</description>
</domain>`

const sampleDomInfo = `Id:             -
Name:           demo
State:          shut off
CPU(s):         2
Max memory:     4194304 KiB
Used memory:    2097152 KiB
Persistent:     yes
Autostart:      disable
`

func withFakeConfigLibvirt(t *testing.T, xml, info string) *fakeConfigLibvirt {
	t.Helper()
	original := virshRun
	t.Cleanup(func() { virshRun = original })
	fake := &fakeConfigLibvirt{xml: xml, info: info}
	virshRun = fake.run
	return fake
}

func TestMemUnitToMiB(t *testing.T) {
	cases := []struct {
		value int64
		unit  string
		want  int
	}{
		{4194304, "KiB", 4096},
		{2048, "MiB", 2048},
		{2, "GiB", 2048},
		{1073741824, "bytes", 1024},
		{4194304, "", 4096},
		{0, "KiB", 0},
	}
	for _, c := range cases {
		if got := memUnitToMiB(c.value, c.unit); got != c.want {
			t.Errorf("memUnitToMiB(%d,%q)=%d, want %d", c.value, c.unit, got, c.want)
		}
	}
}

func TestCollectVirtualMachineConfig(t *testing.T) {
	withFakeConfigLibvirt(t, sampleDomainXML, sampleDomInfo)
	config, err := collectVirtualMachineConfig(context.Background(), "demo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.VCPUs != 2 || config.MaxVCPUs != 4 {
		t.Errorf("vCPUs=%d max=%d, want 2/4", config.VCPUs, config.MaxVCPUs)
	}
	if config.MemoryMiB != 2048 || config.MaxMemoryMiB != 4096 {
		t.Errorf("memory=%d max=%d, want 2048/4096", config.MemoryMiB, config.MaxMemoryMiB)
	}
	if config.Autostart {
		t.Error("autostart should be false")
	}
	if !config.Persistent {
		t.Error("should be persistent")
	}
	if config.Title != "Demo box" || config.Description != "A test VM" {
		t.Errorf("title/desc not parsed: %q / %q", config.Title, config.Description)
	}
}

func TestResolveRejectsOutOfBounds(t *testing.T) {
	current := VirtualMachineConfig{
		VCPUs: 2, MaxVCPUs: 4, MemoryMiB: 2048, MaxMemoryMiB: 4096,
		HostCPUs: 8, HostMemoryMiB: 16384,
	}
	cpus := 99
	if _, err := (&UpdateVirtualMachineConfigRequest{MaxVCPUs: &cpus}).resolve(current); err == nil {
		t.Error("expected rejection of maxVcpus above host")
	}
	mem := 999999
	if _, err := (&UpdateVirtualMachineConfigRequest{MemoryMiB: &mem}).resolve(current); err == nil {
		t.Error("expected rejection of memory above maximum")
	}
	cur := 5
	if _, err := (&UpdateVirtualMachineConfigRequest{VCPUs: &cur}).resolve(current); err == nil {
		t.Error("expected rejection of vCPUs above maximum")
	}
}

func TestResolvePartialUpdate(t *testing.T) {
	current := VirtualMachineConfig{
		VCPUs: 2, MaxVCPUs: 4, MemoryMiB: 2048, MaxMemoryMiB: 4096,
		Autostart: false, Title: "old", HostCPUs: 8, HostMemoryMiB: 16384,
	}
	on := true
	target, err := (&UpdateVirtualMachineConfigRequest{Autostart: &on}).resolve(current)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !target.Autostart || target.VCPUs != 2 || target.MemoryMiB != 2048 || target.Title != "old" {
		t.Errorf("partial update changed unrelated fields: %+v", target)
	}
}

func TestApplyVirtualMachineConfigRaisesCPU(t *testing.T) {
	fake := withFakeConfigLibvirt(t, sampleDomainXML, sampleDomInfo)
	current := VirtualMachineConfig{VCPUs: 2, MaxVCPUs: 4, MemoryMiB: 2048, MaxMemoryMiB: 4096}
	target := current
	target.VCPUs = 6
	target.MaxVCPUs = 6
	if _, err := applyVirtualMachineConfig(context.Background(), "demo", current, target); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(fake.calls, "\n")
	// Maximum must be raised before the current count is applied.
	maxIdx := strings.Index(joined, "setvcpus demo 6 --maximum --config")
	curIdx := strings.Index(joined, "setvcpus demo 6 --config")
	if maxIdx < 0 || curIdx < 0 {
		t.Fatalf("missing setvcpus calls: %q", joined)
	}
	if maxIdx > curIdx {
		t.Errorf("maximum vCPUs must be set before current: %q", joined)
	}
}

func TestApplyVirtualMachineConfigAutostartAndDesc(t *testing.T) {
	fake := withFakeConfigLibvirt(t, sampleDomainXML, sampleDomInfo)
	current := VirtualMachineConfig{VCPUs: 2, MaxVCPUs: 4, MemoryMiB: 2048, MaxMemoryMiB: 4096, Autostart: false, Title: "old"}
	target := current
	target.Autostart = true
	target.Title = "new title"
	if _, err := applyVirtualMachineConfig(context.Background(), "demo", current, target); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(fake.calls, "\n")
	if !strings.Contains(joined, "autostart demo") {
		t.Errorf("expected autostart enable call: %q", joined)
	}
	if !strings.Contains(joined, "desc demo --config --title --new-desc new title") {
		t.Errorf("expected title update call: %q", joined)
	}
}
