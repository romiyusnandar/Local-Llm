package sysmon

import (
	"bufio"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GPUInfo struct {
	Available   bool    `json:"available"`
	Name        string  `json:"name,omitempty"`
	MemUsedMB   uint64  `json:"mem_used_mb,omitempty"`
	MemTotalMB  uint64  `json:"mem_total_mb,omitempty"`
	UtilPercent float64 `json:"util_percent,omitempty"`
}

type Stats struct {
	OS            string  `json:"os"`
	Arch          string  `json:"arch"`
	IsTermux      bool    `json:"is_termux"`
	CPUCores      int     `json:"cpu_cores"`
	CPUPercent    float64 `json:"cpu_percent"`
	RAMTotalMB    uint64  `json:"ram_total_mb"`
	RAMUsedMB     uint64  `json:"ram_used_mb"`
	RAMFreeMB     uint64  `json:"ram_free_mb"`
	RAMPercent    float64 `json:"ram_percent"`
	AppHeapMB     float64 `json:"app_heap_mb"`
	UptimeSeconds int64   `json:"uptime_seconds"`
	GPU           GPUInfo `json:"gpu"`
}

type Monitor struct {
	startTime time.Time
	hasNvidia bool

	mu        sync.Mutex
	prevTotal uint64
	prevIdle  uint64
}

func New() *Monitor {
	_, err := exec.LookPath("nvidia-smi")
	m := &Monitor{
		startTime: time.Now(),
		hasNvidia: err == nil,
	}
	m.prevTotal, m.prevIdle = readCPUStat()
	return m
}

func (m *Monitor) Snapshot() Stats {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	totalMB, usedMB, freeMB := readMemInfo()
	ramPct := 0.0
	if totalMB > 0 {
		ramPct = float64(usedMB) / float64(totalMB) * 100.0
	}

	s := Stats{
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		IsTermux:      os.Getenv("TERMUX_VERSION") != "" || strings.Contains(os.Getenv("PREFIX"), "com.termux"),
		CPUCores:      runtime.NumCPU(),
		CPUPercent:    m.sampleCPU(),
		RAMTotalMB:    totalMB,
		RAMUsedMB:     usedMB,
		RAMFreeMB:     freeMB,
		RAMPercent:    round1(ramPct),
		AppHeapMB:     round1(float64(memStats.Alloc) / (1024 * 1024)),
		UptimeSeconds: int64(time.Since(m.startTime).Seconds()),
	}

	if m.hasNvidia {
		s.GPU = readNvidiaGPU()
	}
	return s
}

func (m *Monitor) sampleCPU() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	total, idle := readCPUStat()
	if total == 0 || m.prevTotal == 0 || total <= m.prevTotal {
		m.prevTotal, m.prevIdle = total, idle
		return 0
	}
	dTotal := float64(total - m.prevTotal)
	dIdle := float64(idle - m.prevIdle)
	m.prevTotal, m.prevIdle = total, idle
	if dTotal <= 0 {
		return 0
	}
	pct := (dTotal - dIdle) / dTotal * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return round1(pct)
}

func readCPUStat() (total, idle uint64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return total, idle
}

// readMemInfo parses /proc/meminfo (works on Linux & Android/Termux).
func readMemInfo() (totalMB, usedMB, freeMB uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()

	var memTotalKB, memAvailKB, memFreeKB uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			memTotalKB = val
		case "MemAvailable:":
			memAvailKB = val
		case "MemFree:":
			memFreeKB = val
		}
	}
	if memAvailKB == 0 {
		memAvailKB = memFreeKB
	}
	totalMB = memTotalKB / 1024
	freeMB = memAvailKB / 1024
	if totalMB > freeMB {
		usedMB = totalMB - freeMB
	}
	return totalMB, usedMB, freeMB
}

func readNvidiaGPU() GPUInfo {
	out, err := exec.Command(
		"nvidia-smi",
		"--query-gpu=name,memory.used,memory.total,utilization.gpu",
		"--format=csv,noheader,nounits",
	).Output()
	if err != nil {
		return GPUInfo{}
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	parts := strings.Split(line, ",")
	if len(parts) < 4 {
		return GPUInfo{}
	}
	used, _ := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
	total, _ := strconv.ParseUint(strings.TrimSpace(parts[2]), 10, 64)
	util, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
	return GPUInfo{
		Available:   true,
		Name:        strings.TrimSpace(parts[0]),
		MemUsedMB:   used,
		MemTotalMB:  total,
		UtilPercent: round1(util),
	}
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
