package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	GotifyURL     string
	GotifyToken   string
	CheckInterval time.Duration
	MemThreshold  float64
	CPUThreshold  float64
	TopN          int
}

func loadConfig() (*Config, error) {
	cfg := &Config{
		GotifyURL:     getEnv("GOTIFY_URL", "http://localhost"),
		CheckInterval: time.Duration(getEnvInt("CHECK_INTERVAL", 30)) * time.Second,
		MemThreshold:  float64(getEnvInt("MEM_THRESHOLD", 90)),
		CPUThreshold:  float64(getEnvInt("CPU_THRESHOLD", 80)),
		TopN:          getEnvInt("TOP_N", 10),
	}

	cfg.GotifyToken = os.Getenv("GOTIFY_TOKEN")
	if cfg.GotifyToken == "" {
		return nil, fmt.Errorf("GOTIFY_TOKEN environment variable is required")
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil && n > 0 {
			return n
		}
	}
	return defaultVal
}

// getMemUsage reads /proc/meminfo and returns memory usage percentage.
func getMemUsage() (float64, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, fmt.Errorf("reading /proc/meminfo: %w", err)
	}

	var memTotal, memAvailable int64
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			memTotal = val
		case "MemAvailable:":
			memAvailable = val
		}
	}

	if memTotal == 0 {
		return 0, fmt.Errorf("could not parse MemTotal from /proc/meminfo")
	}

	return float64(memTotal-memAvailable) / float64(memTotal) * 100, nil
}

// getCPUUsage reads /proc/loadavg and returns 1-minute load as percentage of CPU count.
func getCPUUsage() (float64, error) {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, fmt.Errorf("reading /proc/loadavg: %w", err)
	}

	fields := strings.Fields(string(data))
	if len(fields) < 1 {
		return 0, fmt.Errorf("unexpected /proc/loadavg format")
	}

	load1, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, fmt.Errorf("parsing loadavg 1min: %w", err)
	}

	ncpu := float64(runtime.NumCPU())
	return load1 / ncpu * 100, nil
}

// getTopProcs returns the top N processes sorted by the given ps sort flag.
func getTopProcs(sortBy string, n int) (string, error) {
	cmd := exec.Command("ps", "axo", "pid,comm,%cpu,%mem,rss", "--sort=-"+sortBy)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("running ps: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var result strings.Builder
	result.WriteString(fmt.Sprintf("%-7s  %-20s  %5s  %5s  %8s\n", "PID", "COMMAND", "%CPU", "%MEM", "RSS"))
	result.WriteString("-------  --------------------  -----  -----  --------\n")

	count := 0
	for _, line := range lines[1:] {
		if count >= n {
			break
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		rssKB, _ := strconv.ParseInt(fields[4], 10, 64)
		rssStr := formatBytes(rssKB * 1024)
		result.WriteString(fmt.Sprintf("%-7s  %-20s  %5s  %5s  %8s\n",
			fields[0], truncateString(fields[1], 20), fields[2], fields[3], rssStr))
		count++
	}
	return result.String(), nil
}

func truncateString(s string, maxLen int) string {
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%dB", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%c", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// sendAlert posts a message to the Gotify server.
func sendAlert(cfg *Config, memUsage, cpuUsage float64, memHigh, cpuHigh bool, priority int) error {
	url := fmt.Sprintf("%s/message?token=%s", strings.TrimRight(cfg.GotifyURL, "/"), cfg.GotifyToken)

	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("Memory: %.1f%% (threshold: %.0f%%)\n", memUsage, cfg.MemThreshold))
	msg.WriteString(fmt.Sprintf("CPU Load: %.1f%% (threshold: %.0f%%)\n", cpuUsage, cfg.CPUThreshold))

	if memHigh {
		procs, err := getTopProcs("%mem", cfg.TopN)
		if err == nil {
			msg.WriteString(fmt.Sprintf("\nTop %d processes by memory:\n%s", cfg.TopN, procs))
		}
	}
	if cpuHigh {
		procs, err := getTopProcs("%cpu", cfg.TopN)
		if err == nil {
			msg.WriteString(fmt.Sprintf("\nTop %d processes by CPU:\n%s", cfg.TopN, procs))
		}
	}

	title := "Server Health Alert"
	if memHigh && cpuHigh {
		title = "Server Health Alert - Memory + CPU"
	} else if memHigh {
		title = "Server Health Alert - High Memory"
	} else if cpuHigh {
		title = "Server Health Alert - High CPU"
	}

	body := map[string]interface{}{
		"title":    title,
		"message":  msg.String(),
		"priority": priority,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshaling alert JSON: %w", err)
	}

	resp, err := http.Post(url, "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		return fmt.Errorf("posting to gotify: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("gotify returned status %d", resp.StatusCode)
	}
	return nil
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	log.Printf("server-health-monitor starting: interval=%v mem_threshold=%.0f%% cpu_threshold=%.0f%% gotify_url=%s",
		cfg.CheckInterval, cfg.MemThreshold, cfg.CPUThreshold, cfg.GotifyURL)

	inAlert := false
	ticker := time.NewTicker(cfg.CheckInterval)
	defer ticker.Stop()

	check := func() {
		memUsage, err := getMemUsage()
		if err != nil {
			log.Printf("ERROR getting memory usage: %v", err)
			return
		}

		cpuUsage, err := getCPUUsage()
		if err != nil {
			log.Printf("ERROR getting CPU usage: %v", err)
			return
		}

		memHigh := memUsage >= cfg.MemThreshold
		cpuHigh := cpuUsage >= cfg.CPUThreshold
		alerting := memHigh || cpuHigh

		log.Printf("mem=%.1f%% cpu=%.1f%% alerting=%v", memUsage, cpuUsage, alerting)

		if alerting && !inAlert {
			inAlert = true
			log.Printf("ALERT TRIGGERED: mem=%.1f%% cpu=%.1f%%", memUsage, cpuUsage)

			priority := 5
			if memUsage >= cfg.MemThreshold+5 || cpuUsage >= cfg.CPUThreshold+5 {
				priority = 8
			}

			if err := sendAlert(cfg, memUsage, cpuUsage, memHigh, cpuHigh, priority); err != nil {
				log.Printf("ERROR sending alert: %v", err)
			} else {
				log.Printf("Alert sent to Gotify (priority=%d)", priority)
			}
		} else if !alerting && inAlert {
			inAlert = false
			log.Printf("Alert cleared: metrics back to normal")
		}
	}

	// Run immediately on startup, then on each tick.
	check()
	for range ticker.C {
		check()
	}
}
