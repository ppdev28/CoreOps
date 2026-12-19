package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type fakeLibvirt struct {
	mu       sync.Mutex
	calls    []string
	domains  map[string]bool
	volumes  map[string]bool
	defined  string
	failDef  bool
	failBoot bool
}

func (f *fakeLibvirt) run(_ context.Context, mode string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, strings.TrimSpace(mode+" "+strings.Join(args, " ")))
	switch args[0] {
	case "uri":
		return []byte("qemu:///system\n"), nil
	case "pool-list":
		return []byte("default\nisos\n"), nil
	case "pool-dumpxml":
		if args[2] == "default" {
			return []byte(`<pool type='dir'><available unit='bytes'>10737418240</available><target><path>/var/lib/libvirt/images</path></target></pool>`), nil
		}
		return []byte(`<pool type='dir'><target><path>/srv/iso images</path></target></pool>`), nil
	case "vol-list":
		if args[2] == "default" {
			return []byte(" Name    Path\n----\n debian.iso   /var/lib/libvirt/images/debian.iso\n old.qcow2  /var/lib/libvirt/images/old.qcow2\n"), nil
		}
		return []byte(" Name    Path\n----\n Win 11.ISO   /srv/iso images/Win 11.ISO\n kali.qcow2   /srv/iso images/kali.qcow2\n notes.img   /srv/iso images/notes.img\n"), nil
	case "pool-refresh":
		return []byte("Pool refreshed"), nil
	case "list":
		return []byte("existing\n"), nil
	case "domblklist":
		return []byte(" Target   Source\n----\n vda      /var/lib/libvirt/images/old.qcow2\n sda      -\n"), nil
	case "vol-dumpxml":
		if args[3] == "notes.img" {
			return []byte(`<volume><capacity>10</capacity><target><format type='vmdk'/></target></volume>`), nil
		}
		return []byte(`<volume><capacity unit='bytes'>86000000000</capacity><target><format type='qcow2'/></target></volume>`), nil
	case "net-list":
		return []byte("default\n"), nil
	case "domstate":
		if f.domains[args[2]] {
			return []byte("shut off\n"), nil
		}
		return []byte("error: failed to get domain"), errors.New("exit 1")
	case "vol-info":
		if f.volumes[args[3]] {
			return []byte("Name: x"), nil
		}
		return []byte("error: no volume"), errors.New("exit 1")
	case "vol-create-as":
		f.volumes[args[4]] = true
		return []byte("Vol created"), nil
	case "vol-path":
		return []byte("/var/lib/libvirt/images/" + args[3] + "\n"), nil
	case "vol-delete":
		delete(f.volumes, args[3])
		return nil, nil
	case "define":
		if f.failDef {
			return []byte("error: unsupported configuration"), errors.New("exit 1")
		}
		data, err := os.ReadFile(args[2])
		if err != nil {
			return nil, err
		}
		f.defined = string(data)
		return []byte("Domain defined"), nil
	case "start":
		if f.failBoot {
			return []byte("error: no space"), errors.New("exit 1")
		}
		return []byte("Domain started"), nil
	case "domdisplay":
		return []byte("vnc://127.0.0.1:0\n"), nil
	}
	return nil, errors.New("unexpected virsh call " + args[0])
}

func withFakeLibvirt(t *testing.T) *fakeLibvirt {
	t.Helper()
	if runtime.GOARCH != "amd64" {
		t.Skip("VM creation is only supported on amd64")
	}
	fake := &fakeLibvirt{domains: map[string]bool{"existing": true}, volumes: map[string]bool{"taken.qcow2": true}}
	previous, previousTPM := virshRun, swtpmPath
	virshRun = fake.run
	swtpmPath = filepath.Join(t.TempDir(), "missing-swtpm")
	t.Cleanup(func() { virshRun, swtpmPath = previous, previousTPM })
	return fake
}

func TestVirtualMachineCreateOptionsListsISOsAndNetworks(t *testing.T) {
	withFakeLibvirt(t)
	options := collectVirtualMachineCreateOptions(context.Background())
	if !options.Available || options.Reason != "" {
		t.Fatalf("expected available options, got %+v", options)
	}
	if options.PoolAvailableBytes != 10<<30 || len(options.Networks) != 1 || options.TPMAvailable {
		t.Fatalf("unexpected options %+v", options)
	}
	if len(options.Disks) != 1 || options.Disks[0].Path != "/srv/iso images/kali.qcow2" || options.Disks[0].Format != "qcow2" || options.Disks[0].CapacityBytes != 86000000000 {
		t.Fatalf("expected only the unused qcow2 disk, got %+v", options.Disks)
	}
	if len(options.Images) != 2 || options.Images[0].Path != "/var/lib/libvirt/images/debian.iso" || options.Images[1].Path != "/srv/iso images/Win 11.ISO" || options.Images[1].Name != "Win 11.ISO" {
		t.Fatalf("unexpected images %+v", options.Images)
	}
}

func TestVirtualMachineCreateRequestValidation(t *testing.T) {
	options := VirtualMachineCreateOptions{HostCPUs: 4, HostMemoryMiB: 8192, Networks: []string{"default"}, Images: []VirtualMachineImage{{Path: "/isos/a.iso"}}}
	valid := CreateVirtualMachineRequest{Name: "vm-1", OS: "linux", VCPUs: 2, MemoryMiB: 2048, DiskGiB: 20, InstallImage: "/isos/a.iso"}
	if err := valid.validate(options); err != nil || valid.Network != "default" {
		t.Fatalf("valid request rejected: %v %+v", err, valid)
	}
	for name, change := range map[string]func(*CreateVirtualMachineRequest){
		"bad name":     func(r *CreateVirtualMachineRequest) { r.Name = "../etc" },
		"xml name":     func(r *CreateVirtualMachineRequest) { r.Name = "a<b" },
		"os":           func(r *CreateVirtualMachineRequest) { r.OS = "bsd" },
		"cpus":         func(r *CreateVirtualMachineRequest) { r.VCPUs = 5 },
		"memory":       func(r *CreateVirtualMachineRequest) { r.MemoryMiB = 9000 },
		"disk":         func(r *CreateVirtualMachineRequest) { r.DiskGiB = 0 },
		"unknown iso":  func(r *CreateVirtualMachineRequest) { r.InstallImage = "/etc/shadow" },
		"unknown net":  func(r *CreateVirtualMachineRequest) { r.Network = "bridge0" },
		"memory small": func(r *CreateVirtualMachineRequest) { r.MemoryMiB = 64 },
	} {
		req := valid
		req.Network = ""
		change(&req)
		if err := req.validate(options); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

func TestBuildDomainXMLUsesOSDefaults(t *testing.T) {
	linux, err := buildDomainXML(CreateVirtualMachineRequest{Name: "web", OS: "linux", VCPUs: 2, MemoryMiB: 1024, InstallImage: "/isos/debian.iso", Network: "default"}, "/images/web.qcow2", "qcow2", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<os firmware="efi">`, `machine="q35"`, `bus="virtio"`, `<source file="/isos/debian.iso">`, `<boot order="2">`, `listen="127.0.0.1"`, `org.qemu.guest_agent.0`} {
		if !strings.Contains(string(linux), want) {
			t.Errorf("linux domain missing %s:\n%s", want, linux)
		}
	}
	if strings.Contains(string(linux), "tpm") || strings.Contains(string(linux), "secure-boot") {
		t.Errorf("linux domain must not require TPM or secure boot:\n%s", linux)
	}
	windows, err := buildDomainXML(CreateVirtualMachineRequest{Name: "win", OS: "windows", VCPUs: 4, MemoryMiB: 4096, Network: "default"}, "/images/win.qcow2", "qcow2", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`bus="sata"`, `e1000e`, `name="secure-boot"`, `<smm state="on">`, `<tpm model="tpm-crb">`, `offset="localtime"`} {
		if !strings.Contains(string(windows), want) {
			t.Errorf("windows domain missing %s:\n%s", want, windows)
		}
	}
	if strings.Contains(string(windows), "cdrom") {
		t.Error("no cdrom expected without an installation image")
	}
}

func postCreateVM(t *testing.T, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	recorder := httptest.NewRecorder()
	(&API{}).createVirtualMachine(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/virtual-machines", strings.NewReader(body)))
	decoded := map[string]any{}
	_ = json.Unmarshal(recorder.Body.Bytes(), &decoded)
	return recorder, decoded
}

func TestCreateVirtualMachineHandler(t *testing.T) {
	fake := withFakeLibvirt(t)
	recorder, body := postCreateVM(t, `{"name":"lab","os":"windows","vcpus":1,"memoryMiB":512,"diskGiB":40,"installImage":"/srv/iso images/Win 11.ISO","network":"default","start":true}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body)
	}
	if body["started"] != true || body["display"] != "vnc://127.0.0.1:0" || body["diskPath"] != "/var/lib/libvirt/images/lab.qcow2" {
		t.Fatalf("unexpected response %v", body)
	}
	if warnings := body["warnings"].([]any); len(warnings) != 2 {
		t.Fatalf("expected disk and TPM warnings, got %v", warnings)
	}
	if !strings.Contains(fake.defined, "<name>lab</name>") || !strings.Contains(fake.defined, "Win 11.ISO") {
		t.Fatalf("unexpected domain %s", fake.defined)
	}

	for name, item := range map[string]struct {
		body   string
		status int
	}{
		"unknown field":  {`{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"diskGiB":1,"extra":1}`, 400},
		"existing":       {`{"name":"existing","os":"linux","vcpus":1,"memoryMiB":512,"diskGiB":1}`, 409},
		"existing disk":  {`{"name":"taken","os":"linux","vcpus":1,"memoryMiB":512,"diskGiB":1}`, 409},
		"arbitrary path": {`{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"diskGiB":1,"installImage":"/etc/passwd"}`, 400},
	} {
		if recorder, _ := postCreateVM(t, item.body); recorder.Code != item.status {
			t.Errorf("%s: status %d, want %d (%s)", name, recorder.Code, item.status, recorder.Body)
		}
	}

	fake.failDef = true
	recorder, _ = postCreateVM(t, `{"name":"broken","os":"linux","vcpus":1,"memoryMiB":512,"diskGiB":1}`)
	if recorder.Code != http.StatusBadGateway || fake.volumes["broken.qcow2"] {
		t.Fatalf("define failure must remove the disk: %d %v", recorder.Code, fake.volumes)
	}
	fake.failDef, fake.failBoot = false, true
	recorder, body = postCreateVM(t, `{"name":"noboot","os":"other","vcpus":1,"memoryMiB":512,"diskGiB":1,"start":true}`)
	if recorder.Code != http.StatusCreated || body["started"] != false || body["startError"] == "" {
		t.Fatalf("start failure should keep the created VM: %d %v", recorder.Code, body)
	}
}

func TestBuildDomainXMLBIOSImport(t *testing.T) {
	bios, err := buildDomainXML(CreateVirtualMachineRequest{Name: "kali", OS: "windows", VCPUs: 2, MemoryMiB: 2048, Network: "default", Firmware: "bios"}, "/srv/kali.img", "raw", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"firmware=", "secure-boot", "smm"} {
		if strings.Contains(string(bios), unwanted) {
			t.Errorf("BIOS domain must not contain %s:\n%s", unwanted, bios)
		}
	}
	if !strings.Contains(string(bios), `<driver name="qemu" type="raw">`) {
		t.Errorf("expected raw disk driver:\n%s", bios)
	}
}

func TestCreateVirtualMachineImportsExistingDisk(t *testing.T) {
	fake := withFakeLibvirt(t)
	recorder, body := postCreateVM(t, `{"name":"kali","os":"linux","vcpus":2,"memoryMiB":2048,"diskGiB":0,"sourceDisk":"/srv/iso images/kali.qcow2","firmware":"bios","network":"default"}`)
	if recorder.Code != http.StatusCreated || body["diskPath"] != "/srv/iso images/kali.qcow2" {
		t.Fatalf("import failed: %d %v", recorder.Code, body)
	}
	if !strings.Contains(fake.defined, `<source file="/srv/iso images/kali.qcow2">`) || strings.Contains(fake.defined, "firmware=") {
		t.Fatalf("unexpected imported domain %s", fake.defined)
	}
	for _, call := range fake.calls {
		if strings.Contains(call, "vol-create-as") || strings.Contains(call, "vol-delete") {
			t.Fatalf("import must not create or delete volumes: %v", fake.calls)
		}
	}
	for name, body := range map[string]string{
		"disk in use":      `{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/var/lib/libvirt/images/old.qcow2"}`,
		"unsupported vmdk": `{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/srv/iso images/notes.img"}`,
		"arbitrary path":   `{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/etc/shadow"}`,
		"with iso":         `{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/srv/iso images/kali.qcow2","installImage":"/var/lib/libvirt/images/debian.iso"}`,
		"bad firmware":     `{"name":"x","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/srv/iso images/kali.qcow2","firmware":"coreboot"}`,
	} {
		if recorder, _ := postCreateVM(t, body); recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d (%s)", name, recorder.Code, recorder.Body)
		}
	}
	fake.failDef = true
	if recorder, _ := postCreateVM(t, `{"name":"kali2","os":"linux","vcpus":1,"memoryMiB":512,"sourceDisk":"/srv/iso images/kali.qcow2"}`); recorder.Code != http.StatusBadGateway {
		t.Fatalf("define failure: %d", recorder.Code)
	}
	for _, call := range fake.calls {
		if strings.Contains(call, "vol-delete") {
			t.Fatal("a failed import must never delete the source disk")
		}
	}
}
