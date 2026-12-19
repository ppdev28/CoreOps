package main

import (
	"bufio"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Simple VM creation: a qcow2 disk in the libvirt "default" pool, an optional
// installation ISO already present in an active directory pool, one virtual
// network and UEFI firmware. Everything else uses safe, conventional defaults.

const (
	vmCreatePool       = "default"
	vmMinMemoryMiB     = 256
	vmMinDiskGiB       = 1
	vmMaxDiskGiB       = 4096
	vmMaxCreateRequest = 16 * 1024
)

var (
	vmNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)
	vmCreateMu    sync.Mutex
	// virshRun is replaceable in tests.
	virshRun   = virsh
	swtpmPath  = "/usr/bin/swtpm"
	meminfoDir = "/proc/meminfo"
)

type VirtualMachineImage struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Pool string `json:"pool"`
}

// VirtualMachineDisk is an existing disk image that no libvirt domain uses.
type VirtualMachineDisk struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	Pool          string `json:"pool"`
	Format        string `json:"format"`
	CapacityBytes int64  `json:"capacityBytes"`
}

type VirtualMachineCreateOptions struct {
	Available          bool                  `json:"available"`
	Reason             string                `json:"reason,omitempty"`
	Pool               string                `json:"pool"`
	PoolAvailableBytes int64                 `json:"poolAvailableBytes"`
	Images             []VirtualMachineImage `json:"images"`
	Disks              []VirtualMachineDisk  `json:"disks"`
	Networks           []string              `json:"networks"`
	HostCPUs           int                   `json:"hostCpus"`
	HostMemoryMiB      int                   `json:"hostMemoryMiB"`
	TPMAvailable       bool                  `json:"tpmAvailable"`
}

type CreateVirtualMachineRequest struct {
	Name         string `json:"name"`
	OS           string `json:"os"`
	VCPUs        int    `json:"vcpus"`
	MemoryMiB    int    `json:"memoryMiB"`
	DiskGiB      int    `json:"diskGiB"`
	InstallImage string `json:"installImage"`
	SourceDisk   string `json:"sourceDisk"`
	Firmware     string `json:"firmware"`
	Network      string `json:"network"`
	Start        bool   `json:"start"`
}

type CreateVirtualMachineResponse struct {
	Name       string   `json:"name"`
	DiskPath   string   `json:"diskPath"`
	Started    bool     `json:"started"`
	StartError string   `json:"startError,omitempty"`
	Display    string   `json:"display,omitempty"`
	Warnings   []string `json:"warnings"`
}

func virshText(ctx context.Context, mode string, args ...string) (string, error) {
	output, err := virshRun(ctx, mode, args...)
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return "", errors.New(message)
	}
	return string(output), nil
}

type poolXML struct {
	Type      string `xml:"type,attr"`
	Available int64  `xml:"available"`
	Target    struct {
		Path string `xml:"path"`
	} `xml:"target"`
}

func collectVirtualMachineCreateOptions(ctx context.Context) VirtualMachineCreateOptions {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	options := VirtualMachineCreateOptions{
		Pool:          vmCreatePool,
		Images:        []VirtualMachineImage{},
		Disks:         []VirtualMachineDisk{},
		Networks:      []string{},
		HostCPUs:      runtime.NumCPU(),
		HostMemoryMiB: hostMemoryMiB(),
	}
	if _, err := os.Stat(swtpmPath); err == nil {
		options.TPMAvailable = true
	}
	if runtime.GOARCH != "amd64" {
		options.Reason = "VM creation is currently supported on x86_64 hosts only"
		return options
	}
	if _, err := virshText(ctx, "", "uri"); err != nil {
		options.Reason = "libvirt management access is unavailable; enable it with sudo coreops-setup --add libvirt"
		return options
	}

	pools, err := virshText(ctx, "--readonly", "pool-list", "--name")
	if err != nil {
		options.Reason = "unable to list libvirt storage pools: " + err.Error()
		return options
	}
	defaultFound := false
	inUse := domainDiskSources(ctx)
	for _, pool := range nonEmptyLines(pools) {
		info, err := poolInfo(ctx, pool)
		if err != nil || info.Type != "dir" {
			continue
		}
		if pool == vmCreatePool {
			defaultFound = true
			options.PoolAvailableBytes = info.Available
		}
		// Pick up files copied into the pool directory since libvirt last scanned it.
		_, _ = virshText(ctx, "", "pool-refresh", "--pool", pool)
		for _, volume := range poolVolumes(ctx, pool, info.Target.Path) {
			lower := strings.ToLower(volume.Path)
			switch {
			case strings.HasSuffix(lower, ".iso"):
				options.Images = append(options.Images, volume)
			case diskImageSuffix(lower) && !inUse[volume.Path]:
				if disk, ok := diskVolume(ctx, volume); ok {
					options.Disks = append(options.Disks, disk)
				}
			}
		}
	}
	sort.Slice(options.Images, func(i, j int) bool {
		return strings.ToLower(options.Images[i].Name) < strings.ToLower(options.Images[j].Name)
	})
	sort.Slice(options.Disks, func(i, j int) bool {
		return strings.ToLower(options.Disks[i].Name) < strings.ToLower(options.Disks[j].Name)
	})

	if networks, err := virshText(ctx, "--readonly", "net-list", "--name"); err == nil {
		options.Networks = nonEmptyLines(networks)
	}
	switch {
	case !defaultFound:
		options.Reason = `the libvirt storage pool "default" is not an active directory pool`
	case len(options.Networks) == 0:
		options.Reason = "no active libvirt network is available"
	default:
		options.Available = true
	}
	return options
}

func poolInfo(ctx context.Context, pool string) (poolXML, error) {
	var info poolXML
	text, err := virshText(ctx, "--readonly", "pool-dumpxml", "--pool", pool)
	if err != nil {
		return info, err
	}
	err = xml.Unmarshal([]byte(text), &info)
	return info, err
}

func diskImageSuffix(path string) bool {
	return strings.HasSuffix(path, ".qcow2") || strings.HasSuffix(path, ".img") || strings.HasSuffix(path, ".raw")
}

type volumeXML struct {
	Capacity int64 `xml:"capacity"`
	Target   struct {
		Format struct {
			Type string `xml:"type,attr"`
		} `xml:"format"`
	} `xml:"target"`
}

// diskVolume reads the volume format from libvirt; only qcow2 and raw are offered.
func diskVolume(ctx context.Context, volume VirtualMachineImage) (VirtualMachineDisk, bool) {
	text, err := virshText(ctx, "--readonly", "vol-dumpxml", "--pool", volume.Pool, volume.Name)
	if err != nil {
		return VirtualMachineDisk{}, false
	}
	var info volumeXML
	if xml.Unmarshal([]byte(text), &info) != nil {
		return VirtualMachineDisk{}, false
	}
	format := info.Target.Format.Type
	if format != "qcow2" && format != "raw" {
		return VirtualMachineDisk{}, false
	}
	return VirtualMachineDisk{Name: volume.Name, Path: volume.Path, Pool: volume.Pool, Format: format, CapacityBytes: info.Capacity}, true
}

// domainDiskSources returns every file path attached to a defined domain, so
// a disk that already belongs to another VM is never offered for import.
func domainDiskSources(ctx context.Context) map[string]bool {
	sources := map[string]bool{}
	names, err := virshText(ctx, "--readonly", "list", "--all", "--name")
	if err != nil {
		return sources
	}
	for _, name := range nonEmptyLines(names) {
		text, err := virshText(ctx, "--readonly", "domblklist", "--domain", name)
		if err != nil {
			continue
		}
		for _, line := range nonEmptyLines(text) {
			if index := strings.Index(line, " /"); index >= 0 {
				sources[strings.TrimSpace(line[index+1:])] = true
			}
		}
	}
	return sources
}

// poolVolumes parses the "Name Path" table of virsh vol-list for a directory pool.
func poolVolumes(ctx context.Context, pool, poolPath string) []VirtualMachineImage {
	images := []VirtualMachineImage{}
	if poolPath == "" {
		return images
	}
	text, err := virshText(ctx, "--readonly", "vol-list", "--pool", pool)
	if err != nil {
		return images
	}
	prefix := strings.TrimSuffix(poolPath, "/") + "/"
	for _, line := range nonEmptyLines(text) {
		index := strings.Index(line, " "+prefix)
		if index < 0 {
			continue
		}
		name := strings.TrimSpace(line[:index])
		path := strings.TrimSpace(line[index+1:])
		if name == "" || strings.ContainsAny(path, "\x00\r\n") {
			continue
		}
		images = append(images, VirtualMachineImage{Name: name, Path: path, Pool: pool})
	}
	return images
}

func nonEmptyLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func hostMemoryMiB() int {
	file, err := os.Open(meminfoDir)
	if err != nil {
		return 0
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kib, err := strconv.Atoi(fields[1])
			if err == nil {
				return kib / 1024
			}
		}
	}
	return 0
}

func (options VirtualMachineCreateOptions) disk(path string) (VirtualMachineDisk, bool) {
	for _, disk := range options.Disks {
		if disk.Path == path {
			return disk, true
		}
	}
	return VirtualMachineDisk{}, false
}

func (req *CreateVirtualMachineRequest) validate(options VirtualMachineCreateOptions) error {
	req.Name = strings.TrimSpace(req.Name)
	if !vmNamePattern.MatchString(req.Name) {
		return errors.New("name must be 1-63 characters: letters, digits, '.', '_' or '-', starting with a letter or digit")
	}
	switch req.OS {
	case "linux", "windows", "other":
	default:
		return errors.New(`os must be "linux", "windows" or "other"`)
	}
	maxCPUs := options.HostCPUs
	if maxCPUs < 1 {
		maxCPUs = 1
	}
	if req.VCPUs < 1 || req.VCPUs > maxCPUs {
		return fmt.Errorf("vCPUs must be between 1 and %d", maxCPUs)
	}
	if req.MemoryMiB < vmMinMemoryMiB || (options.HostMemoryMiB > 0 && req.MemoryMiB > options.HostMemoryMiB) {
		return fmt.Errorf("memory must be between %d MiB and the host total (%d MiB)", vmMinMemoryMiB, options.HostMemoryMiB)
	}
	switch req.Firmware {
	case "":
		req.Firmware = "uefi"
	case "uefi", "bios":
	default:
		return errors.New(`firmware must be "uefi" or "bios"`)
	}
	if req.SourceDisk != "" {
		if req.InstallImage != "" {
			return errors.New("an imported disk cannot be combined with an installation image")
		}
		if _, ok := options.disk(req.SourceDisk); !ok {
			return errors.New("the disk to import must be an unused qcow2 or raw volume listed in an active libvirt storage pool")
		}
	} else if req.DiskGiB < vmMinDiskGiB || req.DiskGiB > vmMaxDiskGiB {
		return fmt.Errorf("disk size must be between %d and %d GiB", vmMinDiskGiB, vmMaxDiskGiB)
	}
	if req.InstallImage != "" {
		found := false
		for _, image := range options.Images {
			if image.Path == req.InstallImage {
				found = true
				break
			}
		}
		if !found {
			return errors.New("installation image must be an ISO volume listed in an active libvirt storage pool")
		}
	}
	if req.Network == "" && len(options.Networks) > 0 {
		req.Network = options.Networks[0]
	}
	for _, network := range options.Networks {
		if network == req.Network {
			return nil
		}
	}
	return errors.New("network must be an active libvirt network")
}

// Domain XML model. Only the elements CoreOps sets are modelled; libvirt adds
// PCI controllers, addresses and firmware paths when the domain is defined.
type domainXML struct {
	XMLName  xml.Name `xml:"domain"`
	Type     string   `xml:"type,attr"`
	Name     string   `xml:"name"`
	Memory   sizedXML `xml:"memory"`
	Current  sizedXML `xml:"currentMemory"`
	VCPU     int      `xml:"vcpu"`
	OS       osXML    `xml:"os"`
	Features struct {
		ACPI   *struct{}  `xml:"acpi"`
		APIC   *struct{}  `xml:"apic"`
		HyperV *hypervXML `xml:"hyperv,omitempty"`
		SMM    *stateXML  `xml:"smm,omitempty"`
	} `xml:"features"`
	CPU struct {
		Mode string `xml:"mode,attr"`
	} `xml:"cpu"`
	Clock struct {
		Offset string `xml:"offset,attr"`
	} `xml:"clock"`
	OnPoweroff string     `xml:"on_poweroff"`
	OnReboot   string     `xml:"on_reboot"`
	OnCrash    string     `xml:"on_crash"`
	Devices    devicesXML `xml:"devices"`
}

type sizedXML struct {
	Unit  string `xml:"unit,attr"`
	Value int    `xml:",chardata"`
}

type stateXML struct {
	State string `xml:"state,attr"`
}

type osXML struct {
	Firmware string `xml:"firmware,attr,omitempty"`
	Type     struct {
		Arch    string `xml:"arch,attr"`
		Machine string `xml:"machine,attr"`
		Value   string `xml:",chardata"`
	} `xml:"type"`
	FirmwareFeatures *struct {
		Features []struct {
			Enabled string `xml:"enabled,attr"`
			Name    string `xml:"name,attr"`
		} `xml:"feature"`
	} `xml:"firmware,omitempty"`
}

type hypervXML struct {
	Relaxed   stateXML `xml:"relaxed"`
	VAPIC     stateXML `xml:"vapic"`
	Spinlocks struct {
		State   string `xml:"state,attr"`
		Retries int    `xml:"retries,attr"`
	} `xml:"spinlocks"`
}

type diskXML struct {
	Type   string `xml:"type,attr"`
	Device string `xml:"device,attr"`
	Driver struct {
		Name string `xml:"name,attr"`
		Type string `xml:"type,attr"`
	} `xml:"driver"`
	Source struct {
		File string `xml:"file,attr"`
	} `xml:"source"`
	Target struct {
		Dev string `xml:"dev,attr"`
		Bus string `xml:"bus,attr"`
	} `xml:"target"`
	ReadOnly *struct{} `xml:"readonly"`
	Boot     struct {
		Order int `xml:"order,attr"`
	} `xml:"boot"`
}

type devicesXML struct {
	Disks      []diskXML `xml:"disk"`
	Controller struct {
		Type  string `xml:"type,attr"`
		Model string `xml:"model,attr"`
	} `xml:"controller"`
	Interface struct {
		Type   string `xml:"type,attr"`
		Source struct {
			Network string `xml:"network,attr"`
		} `xml:"source"`
		Model struct {
			Type string `xml:"type,attr"`
		} `xml:"model"`
	} `xml:"interface"`
	Channel *struct {
		Type   string `xml:"type,attr"`
		Target struct {
			Type string `xml:"type,attr"`
			Name string `xml:"name,attr"`
		} `xml:"target"`
	} `xml:"channel,omitempty"`
	Input struct {
		Type string `xml:"type,attr"`
		Bus  string `xml:"bus,attr"`
	} `xml:"input"`
	TPM *struct {
		Model   string `xml:"model,attr"`
		Backend struct {
			Type    string `xml:"type,attr"`
			Version string `xml:"version,attr"`
		} `xml:"backend"`
	} `xml:"tpm,omitempty"`
	Graphics struct {
		Type     string `xml:"type,attr"`
		Port     string `xml:"port,attr"`
		Autoport string `xml:"autoport,attr"`
		Listen   string `xml:"listen,attr"`
	} `xml:"graphics"`
	Video struct {
		Model struct {
			Type string `xml:"type,attr"`
		} `xml:"model"`
	} `xml:"video"`
	MemBalloon struct {
		Model string `xml:"model,attr"`
	} `xml:"memballoon"`
	RNG *struct {
		Model   string `xml:"model,attr"`
		Backend struct {
			Model string `xml:"model,attr"`
			Value string `xml:",chardata"`
		} `xml:"backend"`
	} `xml:"rng,omitempty"`
}

func buildDomainXML(req CreateVirtualMachineRequest, diskPath, diskFormat string, tpm bool) ([]byte, error) {
	windows := req.OS == "windows"
	uefi := req.Firmware != "bios"
	d := domainXML{Type: "kvm", Name: req.Name, VCPU: req.VCPUs}
	d.Memory = sizedXML{Unit: "MiB", Value: req.MemoryMiB}
	d.Current = d.Memory
	if uefi {
		d.OS.Firmware = "efi"
	}
	d.OS.Type.Arch, d.OS.Type.Machine, d.OS.Type.Value = "x86_64", "q35", "hvm"
	d.Features.ACPI, d.Features.APIC = &struct{}{}, &struct{}{}
	d.CPU.Mode = "host-passthrough"
	d.Clock.Offset = "utc"
	d.OnPoweroff, d.OnReboot, d.OnCrash = "destroy", "restart", "destroy"

	diskBus, nicModel, video := "virtio", "virtio", "virtio"
	if windows {
		// Windows installers lack virtio drivers: use emulated devices that work out of the box.
		diskBus, nicModel, video = "sata", "e1000e", "vga"
		d.Clock.Offset = "localtime"
		d.Features.HyperV = &hypervXML{Relaxed: stateXML{"on"}, VAPIC: stateXML{"on"}}
		d.Features.HyperV.Spinlocks.State, d.Features.HyperV.Spinlocks.Retries = "on", 8191
	}
	if windows && uefi {
		d.Features.SMM = &stateXML{State: "on"}
		d.OS.FirmwareFeatures = &struct {
			Features []struct {
				Enabled string `xml:"enabled,attr"`
				Name    string `xml:"name,attr"`
			} `xml:"feature"`
		}{}
		for _, name := range []string{"secure-boot", "enrolled-keys"} {
			d.OS.FirmwareFeatures.Features = append(d.OS.FirmwareFeatures.Features, struct {
				Enabled string `xml:"enabled,attr"`
				Name    string `xml:"name,attr"`
			}{"yes", name})
		}
	}

	var disk diskXML
	disk.Type, disk.Device = "file", "disk"
	disk.Driver.Name, disk.Driver.Type = "qemu", diskFormat
	disk.Source.File = diskPath
	disk.Target.Dev, disk.Target.Bus = "vda", diskBus
	if windows {
		disk.Target.Dev = "sda"
	}
	disk.Boot.Order = 1
	d.Devices.Disks = append(d.Devices.Disks, disk)
	if req.InstallImage != "" {
		var cdrom diskXML
		cdrom.Type, cdrom.Device = "file", "cdrom"
		cdrom.Driver.Name, cdrom.Driver.Type = "qemu", "raw"
		cdrom.Source.File = req.InstallImage
		cdrom.Target.Dev, cdrom.Target.Bus = "sdb", "sata"
		cdrom.ReadOnly = &struct{}{}
		// The empty disk fails to boot, so UEFI falls through to the installer.
		cdrom.Boot.Order = 2
		d.Devices.Disks = append(d.Devices.Disks, cdrom)
	}
	d.Devices.Controller.Type, d.Devices.Controller.Model = "usb", "qemu-xhci"
	d.Devices.Interface.Type = "network"
	d.Devices.Interface.Source.Network = req.Network
	d.Devices.Interface.Model.Type = nicModel
	d.Devices.Input.Type, d.Devices.Input.Bus = "tablet", "usb"
	d.Devices.Graphics.Type, d.Devices.Graphics.Port = "vnc", "-1"
	d.Devices.Graphics.Autoport, d.Devices.Graphics.Listen = "yes", "127.0.0.1"
	d.Devices.Video.Model.Type = video
	d.Devices.MemBalloon.Model = "virtio"
	if windows && tpm {
		d.Devices.TPM = &struct {
			Model   string `xml:"model,attr"`
			Backend struct {
				Type    string `xml:"type,attr"`
				Version string `xml:"version,attr"`
			} `xml:"backend"`
		}{Model: "tpm-crb"}
		d.Devices.TPM.Backend.Type, d.Devices.TPM.Backend.Version = "emulator", "2.0"
	}
	if !windows {
		d.Devices.Channel = &struct {
			Type   string `xml:"type,attr"`
			Target struct {
				Type string `xml:"type,attr"`
				Name string `xml:"name,attr"`
			} `xml:"target"`
		}{Type: "unix"}
		d.Devices.Channel.Target.Type, d.Devices.Channel.Target.Name = "virtio", "org.qemu.guest_agent.0"
		d.Devices.RNG = &struct {
			Model   string `xml:"model,attr"`
			Backend struct {
				Model string `xml:"model,attr"`
				Value string `xml:",chardata"`
			} `xml:"backend"`
		}{Model: "virtio"}
		d.Devices.RNG.Backend.Model, d.Devices.RNG.Backend.Value = "random", "/dev/urandom"
	}
	return xml.MarshalIndent(d, "", "  ")
}

func createVirtualMachine(ctx context.Context, req CreateVirtualMachineRequest, options VirtualMachineCreateOptions) (CreateVirtualMachineResponse, int, error) {
	result := CreateVirtualMachineResponse{Name: req.Name, Warnings: []string{}}
	if _, err := virshText(ctx, "--readonly", "domstate", "--domain", req.Name); err == nil {
		return result, http.StatusConflict, fmt.Errorf("a virtual machine named %q already exists", req.Name)
	}
	if req.OS == "windows" && !options.TPMAvailable {
		result.Warnings = append(result.Warnings, "swtpm is not installed, so the guest has no TPM. Windows 11 setup requires one (sudo apt install swtpm).")
	}
	if req.SourceDisk != "" {
		disk, ok := options.disk(req.SourceDisk)
		if !ok {
			return result, http.StatusBadRequest, errors.New("the disk to import is no longer available")
		}
		// The imported image is used in place and never deleted by CoreOps.
		result.DiskPath = disk.Path
		return defineAndStart(ctx, req, result, disk.Path, disk.Format, options.TPMAvailable, func() {})
	}
	volume := req.Name + ".qcow2"
	if _, err := virshText(ctx, "--readonly", "vol-info", "--pool", vmCreatePool, volume); err == nil {
		return result, http.StatusConflict, fmt.Errorf("a disk %q already exists in the %q pool; remove it or choose another name", volume, vmCreatePool)
	}
	sizeBytes := int64(req.DiskGiB) << 30
	if options.PoolAvailableBytes > 0 && sizeBytes > options.PoolAvailableBytes {
		result.Warnings = append(result.Warnings, fmt.Sprintf("The disk is thin-provisioned and can grow beyond the %d GiB currently free in the %q pool.", options.PoolAvailableBytes>>30, vmCreatePool))
	}
	if _, err := virshText(ctx, "", "vol-create-as", "--pool", vmCreatePool, "--name", volume, "--capacity", strconv.FormatInt(sizeBytes, 10), "--format", "qcow2"); err != nil {
		return result, http.StatusBadGateway, fmt.Errorf("unable to create the disk: %s", err)
	}
	cleanup := func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = virshText(cleanupCtx, "", "vol-delete", "--pool", vmCreatePool, volume)
	}
	diskPath, err := virshText(ctx, "--readonly", "vol-path", "--pool", vmCreatePool, volume)
	diskPath = strings.TrimSpace(diskPath)
	if err != nil || diskPath == "" {
		cleanup()
		return result, http.StatusBadGateway, errors.New("unable to resolve the new disk path")
	}
	result.DiskPath = diskPath
	return defineAndStart(ctx, req, result, diskPath, "qcow2", options.TPMAvailable, cleanup)
}

func defineAndStart(ctx context.Context, req CreateVirtualMachineRequest, result CreateVirtualMachineResponse, diskPath, diskFormat string, tpm bool, cleanup func()) (CreateVirtualMachineResponse, int, error) {
	domain, err := buildDomainXML(req, diskPath, diskFormat, tpm)
	if err != nil {
		cleanup()
		return result, http.StatusInternalServerError, err
	}
	file, err := os.CreateTemp("", "coreops-vm-*.xml")
	if err != nil {
		cleanup()
		return result, http.StatusInternalServerError, errors.New("unable to prepare the domain definition")
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(domain); err != nil {
		file.Close()
		cleanup()
		return result, http.StatusInternalServerError, errors.New("unable to prepare the domain definition")
	}
	file.Close()
	if _, err := virshText(ctx, "", "define", "--file", file.Name()); err != nil {
		cleanup()
		return result, http.StatusBadGateway, fmt.Errorf("libvirt rejected the virtual machine: %s", err)
	}

	if req.Start {
		if _, err := virshText(ctx, "", "start", "--domain", req.Name); err != nil {
			result.StartError = "The virtual machine was created but did not start: " + err.Error()
		} else {
			result.Started = true
			if display, err := virshText(ctx, "--readonly", "domdisplay", "--domain", req.Name); err == nil {
				result.Display = strings.TrimSpace(display)
			}
		}
	}
	return result, http.StatusCreated, nil
}

func (a *API) virtualMachineCreateOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, collectVirtualMachineCreateOptions(r.Context()))
}

func (a *API) createVirtualMachine(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreateVirtualMachineRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, vmMaxCreateRequest))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid create request; use only the supported fields"})
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "request must contain one JSON object"})
		return
	}
	if !vmCreateMu.TryLock() {
		writeJSON(w, http.StatusConflict, ErrorResponse{Error: "another virtual machine is being created; try again shortly"})
		return
	}
	defer vmCreateMu.Unlock()

	options := collectVirtualMachineCreateOptions(r.Context())
	if !options.Available {
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: options.Reason})
		return
	}
	if err := req.validate(options); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	setAuditDetail(r, fmt.Sprintf("create virtual machine %s (%s, %d vCPU, %d MiB, %d GiB)", req.Name, req.OS, req.VCPUs, req.MemoryMiB, req.DiskGiB))
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	result, status, err := createVirtualMachine(ctx, req, options)
	if err != nil {
		writeJSON(w, status, ErrorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, status, result)
}
