package agent

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

type metrics struct {
	T         string  `json:"t"`
	Req       string  `json:"req"`
	CPUCount  int     `json:"cpu_count"`
	CPU       float64 `json:"cpu_percent"`
	Load1     float64 `json:"load1"`
	Load5     float64 `json:"load5"`
	Load15    float64 `json:"load15"`
	MemTotal  uint64  `json:"mem_total"`
	MemUsed   uint64  `json:"mem_used"`
	DiskTotal uint64  `json:"disk_total"`
	DiskFree  uint64  `json:"disk_free"`
	Uptime    float64 `json:"uptime"`
}

// cpuTimes is the busy and total jiffies from /proc/stat; cpu usage is the
// difference between two of them, so each client keeps its last one.
type cpuTimes struct{ busy, total uint64 }

func (c *client) metrics(r request) {
	now := readCPUTimes()
	c.mu.Lock()
	prev := c.cpu
	c.cpu = now
	c.mu.Unlock()

	m := metrics{T: "metrics", Req: r.Req, CPUCount: runtime.NumCPU()}
	if prev.total > 0 && now.total > prev.total && now.busy >= prev.busy {
		m.CPU = float64(now.busy-prev.busy) / float64(now.total-prev.total) * 100
	}
	m.Load1, m.Load5, m.Load15 = readLoadAvg()
	m.MemTotal, m.MemUsed = readMemInfo()
	var st unix.Statfs_t
	if err := unix.Statfs("/", &st); err == nil {
		m.DiskTotal = st.Blocks * uint64(st.Bsize)
		m.DiskFree = st.Bavail * uint64(st.Bsize)
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			m.Uptime, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	c.send(m)
}

func readCPUTimes() cpuTimes {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuTimes{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return cpuTimes{}
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}
	}
	var t cpuTimes
	var idle uint64
	for i, v := range fields[1:] {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			continue
		}
		// guest and guest_nice are already counted in user and nice.
		if i >= 8 {
			break
		}
		t.total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	t.busy = t.total - idle
	return t
}

func readLoadAvg() (float64, float64, float64) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0, 0, 0
	}
	l1, _ := strconv.ParseFloat(f[0], 64)
	l5, _ := strconv.ParseFloat(f[1], 64)
	l15, _ := strconv.ParseFloat(f[2], 64)
	return l1, l5, l15
}

func readMemInfo() (total, used uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var available uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, value, ok := strings.Cut(sc.Text(), ":")
		if !ok || (key != "MemTotal" && key != "MemAvailable") {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if key == "MemTotal" {
			total = kb * 1024
		} else {
			available = kb * 1024
		}
	}
	if total > available {
		used = total - available
	}
	return total, used
}
