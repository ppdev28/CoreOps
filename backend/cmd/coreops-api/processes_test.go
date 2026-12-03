package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestProcessStatUsesResidentPagesAndStableIdentity(t *testing.T) {
	fields := strings.Fields("R 12 0 0 0 0 0 0 0 0 0 23 7 0 0 0 0 4 0 100 0 14")
	row, ok := parseHostProcess(42, "42 (worker ) with spaces) "+strings.Join(fields, " "))
	if !ok || row.Name != "worker ) with spaces" || row.State != "R" || row.ParentPID != 12 ||
		row.Threads != 4 || row.StartTicks != "100" || row.ticks != 30 ||
		row.MemoryBytes == nil || *row.MemoryBytes != uint64(14*os.Getpagesize()) {
		t.Fatalf("unexpected process stat: %+v", row)
	}
	if _, ok := parseHostProcess(42, "42 (short) S 1"); ok {
		t.Fatal("accepted a truncated process stat")
	}

	before := processReading{
		time: time.Now(), cpu: cpuStat{total: 300, idle: 220},
		rows: map[int]hostProcess{42: row, 43: {PID: 43, StartTicks: "99", ticks: 500}},
	}
	row.ticks += 10
	after := processReading{
		time: before.time.Add(time.Second), cpu: cpuStat{total: 400, idle: 280},
		memory: &HostMemory{TotalBytes: 2 * *row.MemoryBytes},
		rows:   map[int]hostProcess{42: row, 43: {PID: 43, StartTicks: "101", ticks: 3}},
	}
	snapshot := compareProcesses(before, after)
	if snapshot.CPUPercent == nil || *snapshot.CPUPercent != 40 || snapshot.IntervalMillis != 1000 {
		t.Fatalf("unexpected host sample: %+v", snapshot)
	}
	for _, process := range snapshot.Processes {
		switch process.PID {
		case 42:
			if process.CPUPercent == nil || *process.CPUPercent != 10 ||
				process.MemoryPercent == nil || *process.MemoryPercent != 50 {
				t.Fatalf("unexpected process measurements: %+v", process)
			}
		case 43:
			if process.CPUPercent != nil {
				t.Fatal("reused PID retained the previous process CPU sample")
			}
		}
	}
}

func TestProcessInventoryAuthorizationAndRealSample(t *testing.T) {
	f := newFileFixture(t)
	for _, role := range []Role{RoleViewer, RoleOperator} {
		if err := f.auth.AddUser(string(role), role, testPassword); err != nil {
			t.Fatal(err)
		}
	}
	signIn := func(role Role) string {
		t.Helper()
		token, _, _, err := f.auth.Login(string(role), testPassword, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	const path = "/api/v1/monitoring/processes"
	if w := f.request("GET", path, nil, ""); w.Code != 401 {
		t.Fatalf("anonymous status: %d", w.Code)
	}
	if w := f.request("GET", path, nil, signIn(RoleViewer)); w.Code != 403 {
		t.Fatalf("viewer status: %d", w.Code)
	}
	w := f.request("GET", path, nil, signIn(RoleOperator))
	var snapshot processSnapshot
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &snapshot) != nil || len(snapshot.Processes) == 0 ||
		snapshot.IntervalMillis < 300 || snapshot.CPUPercent == nil || snapshot.Memory == nil {
		t.Fatalf("invalid process response: %d, %d rows", w.Code, len(snapshot.Processes))
	}
	for _, row := range snapshot.Processes {
		if row.PID == os.Getpid() && row.Name != "" && row.CPUPercent != nil && row.MemoryBytes != nil {
			return
		}
	}
	t.Fatal("the test process was missing metrics in the Linux snapshot")
}
