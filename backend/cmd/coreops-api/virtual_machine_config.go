package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// VirtualMachineConfig is the editable configuration of an existing domain.
// Values reflect the persistent (inactive) definition, i.e. what applies on
// the next boot; live changes are applied best-effort when the domain runs.
type VirtualMachineConfig struct {
	Name          string `json:"name"`
	State         string `json:"state"`
	Running       bool   `json:"running"`
	Persistent    bool   `json:"persistent"`
	VCPUs         int    `json:"vcpus"`
	MaxVCPUs      int    `json:"maxVcpus"`
	MemoryMiB     int    `json:"memoryMiB"`
	MaxMemoryMiB  int    `json:"maxMemoryMiB"`
	Autostart     bool   `json:"autostart"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Display       string `json:"display,omitempty"`
	HostCPUs      int    `json:"hostCpus"`
	HostMemoryMiB int    `json:"hostMemoryMiB"`
}

// UpdateVirtualMachineConfigRequest carries the fields to change. Every field
// is optional; a nil pointer leaves the current value untouched.
type UpdateVirtualMachineConfigRequest struct {
	VCPUs        *int    `json:"vcpus"`
	MaxVCPUs     *int    `json:"maxVcpus"`
	MemoryMiB    *int    `json:"memoryMiB"`
	MaxMemoryMiB *int    `json:"maxMemoryMiB"`
	Autostart    *bool   `json:"autostart"`
	Title        *string `json:"title"`
	Description  *string `json:"description"`
}

type UpdateVirtualMachineConfigResponse struct {
	Config   VirtualMachineConfig `json:"config"`
	Warnings []string             `json:"warnings"`
}

const vmMaxConfigRequest = 8 * 1024

// vmDomainXML extracts the subset of the domain definition we edit.
type vmDomainXML struct {
	VCPU struct {
		Current string `xml:"current,attr"`
		Max     int    `xml:",chardata"`
	} `xml:"vcpu"`
	Memory struct {
		Unit  string `xml:"unit,attr"`
		Value int64  `xml:",chardata"`
	} `xml:"memory"`
	CurrentMemory struct {
		Unit  string `xml:"unit,attr"`
		Value int64  `xml:",chardata"`
	} `xml:"currentMemory"`
	Title       string `xml:"title"`
	Description string `xml:"description"`
}

// memUnitToMiB converts a libvirt memory quantity to MiB.
func memUnitToMiB(value int64, unit string) int {
	if value <= 0 {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "", "kib", "k", "kb":
		return int(value / 1024)
	case "mib", "m", "mb":
		return int(value)
	case "gib", "g", "gb":
		return int(value * 1024)
	case "tib", "t", "tb":
		return int(value * 1024 * 1024)
	case "bytes", "b":
		return int(value / (1024 * 1024))
	default:
		return int(value / 1024)
	}
}

func collectVirtualMachineConfig(ctx context.Context, name string) (VirtualMachineConfig, error) {
	name = strings.TrimSpace(name)
	if !vmNamePattern.MatchString(name) {
		return VirtualMachineConfig{}, errors.New("invalid virtual machine name")
	}

	readCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	rawXML, err := virshText(readCtx, "--readonly", "dumpxml", "--inactive", name)
	if err != nil {
		return VirtualMachineConfig{}, fmt.Errorf("unable to read virtual machine %q: %s", name, err)
	}

	var parsed vmDomainXML
	if err := xml.Unmarshal([]byte(rawXML), &parsed); err != nil {
		return VirtualMachineConfig{}, fmt.Errorf("unable to parse virtual machine %q definition", name)
	}

	config := VirtualMachineConfig{
		Name:          name,
		MaxVCPUs:      parsed.VCPU.Max,
		MaxMemoryMiB:  memUnitToMiB(parsed.Memory.Value, parsed.Memory.Unit),
		MemoryMiB:     memUnitToMiB(parsed.CurrentMemory.Value, parsed.CurrentMemory.Unit),
		Title:         strings.TrimSpace(parsed.Title),
		Description:   strings.TrimSpace(parsed.Description),
		HostCPUs:      runtime.NumCPU(),
		HostMemoryMiB: hostMemoryMiB(),
	}
	if config.MaxVCPUs < 1 {
		config.MaxVCPUs = 1
	}
	// current vCPUs: the "current" attribute, or the maximum when absent.
	config.VCPUs = config.MaxVCPUs
	if current := strings.TrimSpace(parsed.VCPU.Current); current != "" {
		if n, err := strconv.Atoi(current); err == nil && n > 0 {
			config.VCPUs = n
		}
	}
	if config.MaxMemoryMiB > 0 && (config.MemoryMiB <= 0 || config.MemoryMiB > config.MaxMemoryMiB) {
		config.MemoryMiB = config.MaxMemoryMiB
	}

	// dominfo for state, persistence and autostart.
	if info, err := virshText(readCtx, "--readonly", "dominfo", name); err == nil {
		for _, line := range strings.Split(info, "\n") {
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(value)
			switch key {
			case "State":
				config.State = value
			case "Autostart":
				config.Autostart = value == "enable"
			case "Persistent":
				config.Persistent = value == "yes"
			}
		}
	}
	if config.State == "" {
		if state, err := virtualMachineState(readCtx, name); err == nil {
			config.State = state
		}
	}
	config.Running = config.State == "running"

	if config.Running {
		if display, err := virshText(readCtx, "--readonly", "domdisplay", "--domain", name); err == nil {
			config.Display = strings.TrimSpace(display)
		}
	}

	return config, nil
}

// validate checks the requested values against the host and each other,
// returning the resolved target configuration.
func (req *UpdateVirtualMachineConfigRequest) resolve(current VirtualMachineConfig) (VirtualMachineConfig, error) {
	target := current

	if req.MaxVCPUs != nil {
		target.MaxVCPUs = *req.MaxVCPUs
	}
	if req.VCPUs != nil {
		target.VCPUs = *req.VCPUs
	}
	if req.MaxMemoryMiB != nil {
		target.MaxMemoryMiB = *req.MaxMemoryMiB
	}
	if req.MemoryMiB != nil {
		target.MemoryMiB = *req.MemoryMiB
	}
	if req.Autostart != nil {
		target.Autostart = *req.Autostart
	}
	if req.Title != nil {
		target.Title = strings.TrimSpace(*req.Title)
	}
	if req.Description != nil {
		target.Description = strings.TrimSpace(*req.Description)
	}

	hostCPUs := current.HostCPUs
	if hostCPUs < 1 {
		hostCPUs = 1
	}
	if target.MaxVCPUs < 1 || target.MaxVCPUs > hostCPUs {
		return VirtualMachineConfig{}, fmt.Errorf("maximum vCPUs must be between 1 and the host total (%d)", hostCPUs)
	}
	if target.VCPUs < 1 || target.VCPUs > target.MaxVCPUs {
		return VirtualMachineConfig{}, fmt.Errorf("vCPUs must be between 1 and the maximum (%d)", target.MaxVCPUs)
	}
	if target.MaxMemoryMiB < vmMinMemoryMiB || (current.HostMemoryMiB > 0 && target.MaxMemoryMiB > current.HostMemoryMiB) {
		return VirtualMachineConfig{}, fmt.Errorf("maximum memory must be between %d MiB and the host total (%d MiB)", vmMinMemoryMiB, current.HostMemoryMiB)
	}
	if target.MemoryMiB < vmMinMemoryMiB || target.MemoryMiB > target.MaxMemoryMiB {
		return VirtualMachineConfig{}, fmt.Errorf("memory must be between %d MiB and the maximum (%d MiB)", vmMinMemoryMiB, target.MaxMemoryMiB)
	}
	if len(target.Title) > 255 || strings.ContainsAny(target.Title, "\r\n") {
		return VirtualMachineConfig{}, errors.New("title must be a single line of at most 255 characters")
	}
	if len(target.Description) > 4096 {
		return VirtualMachineConfig{}, errors.New("description must be at most 4096 characters")
	}
	return target, nil
}

func applyVirtualMachineConfig(ctx context.Context, name string, current, target VirtualMachineConfig) ([]string, error) {
	warnings := []string{}
	run := func(args ...string) error {
		_, err := virshText(ctx, "", args...)
		return err
	}

	// CPU: raise the maximum first, apply current, then lower the maximum, so
	// the current count never exceeds the maximum at any step.
	if target.MaxVCPUs != current.MaxVCPUs || target.VCPUs != current.VCPUs {
		if target.MaxVCPUs > current.MaxVCPUs {
			if err := run("setvcpus", name, strconv.Itoa(target.MaxVCPUs), "--maximum", "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set maximum vCPUs: %s", err)
			}
		}
		if target.VCPUs != current.VCPUs {
			if err := run("setvcpus", name, strconv.Itoa(target.VCPUs), "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set vCPUs: %s", err)
			}
			if target.Running {
				if err := run("setvcpus", name, strconv.Itoa(target.VCPUs), "--live"); err != nil {
					warnings = append(warnings, "vCPU count will change after the next restart")
				}
			}
		}
		if target.MaxVCPUs < current.MaxVCPUs {
			if err := run("setvcpus", name, strconv.Itoa(target.MaxVCPUs), "--maximum", "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set maximum vCPUs: %s", err)
			}
		}
		if target.MaxVCPUs != current.MaxVCPUs && target.Running {
			warnings = append(warnings, "maximum vCPUs will change after the next restart")
		}
	}

	// Memory: same ordering, values passed to virsh in KiB.
	if target.MaxMemoryMiB != current.MaxMemoryMiB || target.MemoryMiB != current.MemoryMiB {
		maxKiB := strconv.Itoa(target.MaxMemoryMiB * 1024)
		curKiB := strconv.Itoa(target.MemoryMiB * 1024)
		if target.MaxMemoryMiB > current.MaxMemoryMiB {
			if err := run("setmaxmem", name, maxKiB, "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set maximum memory: %s", err)
			}
		}
		if target.MemoryMiB != current.MemoryMiB {
			if err := run("setmem", name, curKiB, "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set memory: %s", err)
			}
			if target.Running {
				if err := run("setmem", name, curKiB, "--live"); err != nil {
					warnings = append(warnings, "memory will change after the next restart")
				}
			}
		}
		if target.MaxMemoryMiB < current.MaxMemoryMiB {
			if err := run("setmaxmem", name, maxKiB, "--config"); err != nil {
				return warnings, fmt.Errorf("unable to set maximum memory: %s", err)
			}
		}
		if target.MaxMemoryMiB != current.MaxMemoryMiB && target.Running {
			warnings = append(warnings, "maximum memory will change after the next restart")
		}
	}

	if target.Autostart != current.Autostart {
		args := []string{"autostart", name}
		if !target.Autostart {
			args = []string{"autostart", "--disable", name}
		}
		if err := run(args...); err != nil {
			return warnings, fmt.Errorf("unable to change autostart: %s", err)
		}
	}

	if target.Title != current.Title {
		if err := run("desc", name, "--config", "--title", "--new-desc", target.Title); err != nil {
			return warnings, fmt.Errorf("unable to set title: %s", err)
		}
	}
	if target.Description != current.Description {
		if err := run("desc", name, "--config", "--new-desc", target.Description); err != nil {
			return warnings, fmt.Errorf("unable to set description: %s", err)
		}
	}

	return warnings, nil
}

func (a *API) virtualMachineConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	config, err := collectVirtualMachineConfig(r.Context(), r.PathValue("name"))
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, config)
}

func (a *API) updateVirtualMachineConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	name := strings.TrimSpace(r.PathValue("name"))

	var req UpdateVirtualMachineConfigRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, vmMaxConfigRequest))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid update request; use only the supported fields"})
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "request must contain one JSON object"})
		return
	}

	if !vmCreateMu.TryLock() {
		writeJSON(w, http.StatusConflict, ErrorResponse{Error: "another virtual machine operation is in progress; try again shortly"})
		return
	}
	defer vmCreateMu.Unlock()

	current, err := collectVirtualMachineConfig(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if !current.Persistent {
		writeJSON(w, http.StatusConflict, ErrorResponse{Error: "only persistent virtual machines can be edited"})
		return
	}

	target, err := req.resolve(current)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	setAuditDetail(r, fmt.Sprintf("update virtual machine %s (%d/%d vCPU, %d/%d MiB, autostart=%t)",
		name, target.VCPUs, target.MaxVCPUs, target.MemoryMiB, target.MaxMemoryMiB, target.Autostart))

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	warnings, err := applyVirtualMachineConfig(ctx, name, current, target)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	updated, err := collectVirtualMachineConfig(ctx, name)
	if err != nil {
		updated = target
	}
	writeJSON(w, http.StatusOK, UpdateVirtualMachineConfigResponse{Config: updated, Warnings: warnings})
}
