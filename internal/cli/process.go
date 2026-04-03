package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func Start(slug string, cfg *Config) error {
	if !IsInstalled(slug) {
		return fmt.Errorf("%s is not installed (use 'stockyard install %s')", slug, slug)
	}

	if IsRunning(slug) {
		meta, _ := LoadToolMeta(slug)
		fmt.Printf("  %s is already running (PID %d, port %d)\n", slug, meta.PID, meta.Port)
		return nil
	}

	meta, err := LoadToolMeta(slug)
	if err != nil {
		return fmt.Errorf("reading tool metadata: %w", err)
	}

	// Check binary exists
	if _, err := os.Stat(meta.BinaryPath); err != nil {
		return fmt.Errorf("binary not found at %s (try 'stockyard install %s')", meta.BinaryPath, slug)
	}

	// Open log file
	logPath := logFilePath(cfg, slug)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}

	// Build command
	cmd := exec.Command(meta.BinaryPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Dir = meta.DataDir

	// Environment
	env := os.Environ()
	env = append(env,
		fmt.Sprintf("PORT=%d", meta.Port),
		fmt.Sprintf("DATA_DIR=%s", meta.DataDir),
	)
	if cfg.LicenseKey != "" {
		env = append(env, fmt.Sprintf("STOCKYARD_LICENSE_KEY=%s", cfg.LicenseKey))
	}
	cmd.Env = env

	// Set process group so children don't die with us
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("starting %s: %w", slug, err)
	}

	logFile.Close()

	// Save PID
	meta.PID = cmd.Process.Pid
	if err := SaveToolMeta(meta); err != nil {
		return fmt.Errorf("saving PID: %w", err)
	}

	// Wait a moment and check health
	fmt.Printf("  Starting %s on :%d (PID %d)...\n", slug, meta.Port, meta.PID)

	// Don't block on the process
	go func() {
		cmd.Wait()
	}()

	// Give it a second to start up
	time.Sleep(2 * time.Second)

	if !processExists(meta.PID) {
		// Process died immediately - show last few log lines
		fmt.Printf("  ✗ %s exited immediately. Check logs:\n", slug)
		showLastLogLines(logPath, 5)
		meta.PID = 0
		SaveToolMeta(meta)
		return fmt.Errorf("%s failed to start", slug)
	}

	// Try health check
	healthy := checkHealth(meta.Port)
	if healthy {
		fmt.Printf("  ✓ %s is running and healthy on :%d\n", slug, meta.Port)
	} else {
		fmt.Printf("  ⚠ %s is running (PID %d) but health check failed — may still be starting\n", slug, meta.PID)
	}

	return nil
}

func Stop(slug string) error {
	meta, err := LoadToolMeta(slug)
	if err != nil {
		return fmt.Errorf("%s is not installed", slug)
	}

	if meta.PID == 0 {
		return nil
	}

	proc, err := os.FindProcess(meta.PID)
	if err != nil {
		meta.PID = 0
		SaveToolMeta(meta)
		return nil
	}

	// Send SIGTERM
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		// Process probably already dead
		meta.PID = 0
		SaveToolMeta(meta)
		return nil
	}

	fmt.Printf("  Stopping %s (PID %d)...\n", slug, meta.PID)

	// Wait up to 5 seconds
	done := make(chan bool, 1)
	go func() {
		for i := 0; i < 50; i++ {
			if !processExists(meta.PID) {
				done <- true
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		done <- false
	}()

	if stopped := <-done; !stopped {
		// Force kill
		proc.Signal(syscall.SIGKILL)
		time.Sleep(500 * time.Millisecond)
	}

	meta.PID = 0
	SaveToolMeta(meta)
	fmt.Printf("  ✓ %s stopped\n", slug)
	return nil
}

func Restart(slug string, cfg *Config) error {
	if err := Stop(slug); err != nil {
		return err
	}
	return Start(slug, cfg)
}

type ToolStatus struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Port     int    `json:"port"`
	PID      int    `json:"pid"`
	Status   string `json:"status"` // "running", "stopped", "unhealthy"
	Healthy  bool   `json:"healthy"`
	Uptime   string `json:"uptime,omitempty"`
	Category string `json:"category"`
}

func GetStatus(slug string) (*ToolStatus, error) {
	meta, err := LoadToolMeta(slug)
	if err != nil {
		return nil, fmt.Errorf("%s is not installed", slug)
	}

	info, _ := LookupTool(slug)
	name := slug
	category := ""
	if info != nil {
		name = info.Name
		category = info.Category
	}

	status := &ToolStatus{
		Slug:     slug,
		Name:     name,
		Version:  meta.Version,
		Port:     meta.Port,
		PID:      meta.PID,
		Category: category,
	}

	if meta.PID > 0 && processExists(meta.PID) {
		status.Status = "running"
		status.Healthy = checkHealth(meta.Port)
		if !status.Healthy {
			status.Status = "unhealthy"
		}
		// Calculate uptime from installed_at (rough approximation)
		if t, err := time.Parse(time.RFC3339, meta.InstalledAt); err == nil {
			status.Uptime = formatDuration(time.Since(t))
		}
	} else {
		status.Status = "stopped"
		status.PID = 0
		// Clear stale PID
		if meta.PID > 0 {
			meta.PID = 0
			SaveToolMeta(meta)
		}
	}

	return status, nil
}

func IsRunning(slug string) bool {
	meta, err := LoadToolMeta(slug)
	if err != nil {
		return false
	}
	return meta.PID > 0 && processExists(meta.PID)
}

func processExists(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

func checkHealth(port int) bool {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://localhost:%d/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func logFilePath(cfg *Config, slug string) string {
	return fmt.Sprintf("%s/%s.log", cfg.LogDir, slug)
}

func showLastLogLines(path string, n int) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	start := len(lines) - n
	if start < 0 {
		start = 0
	}
	for _, line := range lines[start:] {
		fmt.Printf("    %s\n", line)
	}
}

func formatDuration(d time.Duration) string {
	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func GetLogs(slug string, cfg *Config, lines int) (string, error) {
	path := logFilePath(cfg, slug)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "(no logs yet)", nil
		}
		return "", err
	}

	allLines := strings.Split(strings.TrimSpace(string(data)), "\n")
	start := len(allLines) - lines
	if start < 0 {
		start = 0
	}
	return strings.Join(allLines[start:], "\n"), nil
}

func GetAllStatus() ([]ToolStatus, error) {
	installed, err := InstalledTools()
	if err != nil {
		return nil, err
	}

	var statuses []ToolStatus
	for _, meta := range installed {
		st, err := GetStatus(meta.Slug)
		if err != nil {
			continue
		}
		statuses = append(statuses, *st)
	}
	return statuses, nil
}

// HealthResponse is what /health typically returns
type HealthResponse struct {
	Status  string          `json:"status"`
	Version string          `json:"version,omitempty"`
	Extras  json.RawMessage `json:"-"`
}

func GetHealthDetail(port int) (*HealthResponse, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://localhost:%d/health", port))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var hr HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&hr); err != nil {
		return &HealthResponse{Status: strconv.Itoa(resp.StatusCode)}, nil
	}
	return &hr, nil
}
