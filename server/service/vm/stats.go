package vm

import (
	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/stream"
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type cpuSnapshot struct {
	idle  uint64
	total uint64
}

func (s *Service) GetStats(c *gin.Context) {
	var rsp proto.Response

	cpuPercent, _ := cpuPercent()
	memoryTotal, memoryUsed, memoryPercent, _ := memoryUsage()
	load1, load5, load15, _ := loadAverage()
	uptimeSeconds, _ := uptime()

	rsp.OkRspWithData(c, &proto.GetStatsRsp{
		CPUPercent:    round1(cpuPercent),
		MemoryTotal:   memoryTotal,
		MemoryUsed:    memoryUsed,
		MemoryPercent: round1(memoryPercent),
		Load1:         load1,
		Load5:         load5,
		Load15:        load15,
		UptimeSeconds: uptimeSeconds,
		FPS:           stream.GetFrameRateCounter().GetFPS(),
	})
}

func cpuPercent() (float64, error) {
	first, err := readCPUSnapshot()
	if err != nil {
		return 0, err
	}

	time.Sleep(100 * time.Millisecond)

	second, err := readCPUSnapshot()
	if err != nil {
		return 0, err
	}

	totalDelta := second.total - first.total
	if totalDelta == 0 {
		return 0, nil
	}

	idleDelta := second.idle - first.idle
	return float64(totalDelta-idleDelta) * 100 / float64(totalDelta), nil
}

func readCPUSnapshot() (cpuSnapshot, error) {
	raw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuSnapshot{}, err
	}

	line := strings.SplitN(string(raw), "\n", 2)[0]
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuSnapshot{}, nil
	}

	var values []uint64
	for _, field := range fields[1:] {
		value, _ := strconv.ParseUint(field, 10, 64)
		values = append(values, value)
	}

	var total uint64
	for _, value := range values {
		total += value
	}

	idle := values[3]
	if len(values) > 4 {
		idle += values[4]
	}

	return cpuSnapshot{idle: idle, total: total}, nil
}

func memoryUsage() (total uint64, used uint64, percent float64, err error) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() {
		_ = file.Close()
	}()

	values := make(map[string]uint64)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}

		key := strings.TrimSuffix(fields[0], ":")
		value, _ := strconv.ParseUint(fields[1], 10, 64)
		values[key] = value * 1024
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, 0, err
	}

	total = values["MemTotal"]
	available := values["MemAvailable"]
	if total == 0 {
		return 0, 0, 0, nil
	}
	if available > total {
		available = total
	}

	used = total - available
	percent = float64(used) * 100 / float64(total)
	return total, used, percent, nil
}

func loadAverage() (float64, float64, float64, error) {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0, err
	}

	fields := strings.Fields(string(raw))
	if len(fields) < 3 {
		return 0, 0, 0, nil
	}

	load1, _ := strconv.ParseFloat(fields[0], 64)
	load5, _ := strconv.ParseFloat(fields[1], 64)
	load15, _ := strconv.ParseFloat(fields[2], 64)
	return load1, load5, load15, nil
}

func uptime() (uint64, error) {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}

	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0, nil
	}

	seconds, _ := strconv.ParseFloat(fields[0], 64)
	return uint64(seconds), nil
}

func round1(value float64) float64 {
	return float64(int(value*10+0.5)) / 10
}
