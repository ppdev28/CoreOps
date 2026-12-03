package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxSampledProcesses = 32768

type hostProcess struct {
	PID           int      `json:"pid"`
	ParentPID     int      `json:"parentPid"`
	StartTicks    string   `json:"startTicks"`
	Name          string   `json:"name"`
	State         string   `json:"state"`
	User          string   `json:"user"`
	Threads       int      `json:"threads"`
	CPUPercent    *float64 `json:"cpuPercent"`
	MemoryPercent *float64 `json:"memoryPercent"`
	MemoryBytes   *uint64  `json:"memoryBytes"`
	ticks         uint64
}

type processReading struct {
	time    time.Time
	cpu     cpuStat
	memory  *HostMemory
	rows    map[int]hostProcess
	partial bool
}

type processSnapshot struct {
	Timestamp      time.Time     `json:"timestamp"`
	IntervalMillis int64         `json:"intervalMillis"`
	CPUPercent     *float64      `json:"cpuPercent"`
	Memory         *HostMemory   `json:"memory"`
	Processes      []hostProcess `json:"processes"`
	Partial        bool          `json:"partial"`
}

type processMonitor struct {
	gate     chan struct{}
	previous processReading
	latest   processSnapshot
}

func newProcessMonitor() *processMonitor {
	return &processMonitor{gate: make(chan struct{}, 1)}
}

func (m *processMonitor) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	snapshot, err := m.snapshot(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("Unable to sample Linux processes"))
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (m *processMonitor) snapshot(ctx context.Context) (processSnapshot, error) {
	select {
	case m.gate <- struct{}{}:
		defer func() { <-m.gate }()
	case <-ctx.Done():
		return processSnapshot{}, ctx.Err()
	}
	if time.Since(m.latest.Timestamp) < time.Second {
		return m.latest, nil
	}
	before := m.previous
	if time.Since(before.time) > 30*time.Second {
		var err error
		before, err = readProcesses(ctx)
		if err != nil {
			return processSnapshot{}, err
		}
		timer := time.NewTimer(400 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return processSnapshot{}, ctx.Err()
		}
	}
	after, err := readProcesses(ctx)
	if err != nil {
		return processSnapshot{}, err
	}
	m.previous = after
	m.latest = compareProcesses(before, after)
	return m.latest, nil
}

func compareProcesses(before, after processReading) processSnapshot {
	result := processSnapshot{
		Timestamp: after.time, IntervalMillis: after.time.Sub(before.time).Milliseconds(),
		Memory: after.memory, Processes: make([]hostProcess, 0, len(after.rows)), Partial: after.partial,
	}
	var total uint64
	if after.cpu.total > before.cpu.total {
		total = after.cpu.total - before.cpu.total
		if after.cpu.idle >= before.cpu.idle {
			idle := min(total, after.cpu.idle-before.cpu.idle)
			cpu := percent64(total-idle, total)
			result.CPUPercent = &cpu
		}
	}
	for pid, row := range after.rows {
		old, found := before.rows[pid]
		if total > 0 && found && row.StartTicks == old.StartTicks && row.ticks >= old.ticks {
			cpu := percent64(min(row.ticks-old.ticks, total), total)
			row.CPUPercent = &cpu
		}
		if after.memory != nil && row.MemoryBytes != nil {
			memory := percent64(*row.MemoryBytes, after.memory.TotalBytes)
			row.MemoryPercent = &memory
		}
		result.Processes = append(result.Processes, row)
	}
	return result
}

func readProcesses(ctx context.Context) (processReading, error) {
	const proc = "/proc"
	cpu, err := readCPUStat(filepath.Join(proc, "stat"))
	if err != nil {
		return processReading{}, err
	}
	folder, err := os.Open(proc)
	if err != nil {
		return processReading{}, err
	}
	defer folder.Close()
	reading := processReading{time: time.Now().UTC(), cpu: cpu, rows: make(map[int]hostProcess)}
	if mem, err := readMemory(filepath.Join(proc, "meminfo")); err == nil {
		reading.memory = &mem
	}
	users := processUsers()
	count := 0
	for {
		names, readErr := folder.Readdirnames(256)
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return processReading{}, err
			}
			pid, err := strconv.Atoi(name)
			if err != nil || pid <= 0 {
				continue
			}
			if count == maxSampledProcesses {
				reading.partial = true
				return reading, nil
			}
			count++
			dir := filepath.Join(proc, name)
			stat, err := os.ReadFile(filepath.Join(dir, "stat"))
			if err != nil {
				reading.partial = reading.partial || !errors.Is(err, os.ErrNotExist)
				continue
			}
			row, ok := parseHostProcess(pid, string(stat))
			if !ok {
				reading.partial = true
				continue
			}
			row.User = processUser(filepath.Join(dir, "status"), users)
			reading.rows[pid] = row
		}
		if errors.Is(readErr, io.EOF) {
			return reading, nil
		}
		if readErr != nil {
			return processReading{}, readErr
		}
	}
}

func parseHostProcess(pid int, stat string) (hostProcess, bool) {
	open, close := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
	if open < 0 || close <= open {
		return hostProcess{}, false
	}
	// The command name may itself contain spaces, parentheses and newlines.
	fields := strings.Fields(stat[close+1:])
	if len(fields) < 22 || len(fields[0]) != 1 {
		return hostProcess{}, false
	}
	parent, parentErr := strconv.Atoi(fields[1])
	user, userErr := strconv.ParseUint(fields[11], 10, 64)
	kernel, kernelErr := strconv.ParseUint(fields[12], 10, 64)
	threads, threadErr := strconv.Atoi(fields[17])
	start, startErr := strconv.ParseUint(fields[19], 10, 64)
	rss, rssErr := strconv.ParseInt(fields[21], 10, 64)
	if parentErr != nil || userErr != nil || kernelErr != nil || threadErr != nil || startErr != nil || rssErr != nil {
		return hostProcess{}, false
	}
	row := hostProcess{
		PID: pid, ParentPID: parent, Name: stat[open+1 : close], State: fields[0],
		Threads: threads, StartTicks: strconv.FormatUint(start, 10), ticks: user + kernel,
	}
	if rss >= 0 {
		bytes := uint64(rss) * uint64(os.Getpagesize())
		row.MemoryBytes = &bytes
	}
	return row, true
}

func processUsers() map[string]string {
	users := make(map[string]string)
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return users
	}
	defer f.Close()
	scanner := bufio.NewScanner(io.LimitReader(f, 1<<20))
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), ":", 4)
		if len(parts) == 4 {
			users[parts[2]] = parts[0]
		}
	}
	return users
}

func processUser(path string, users map[string]string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if value, ok := strings.CutPrefix(scanner.Text(), "Uid:"); ok {
			ids := strings.Fields(value)
			if len(ids) >= 2 {
				if user, ok := users[ids[1]]; ok {
					return user
				}
				return ids[1]
			}
			break
		}
	}
	return ""
}
