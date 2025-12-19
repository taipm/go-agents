// Package main provides an example IT Support crew implementation.
package main

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	goagents "github.com/taipm/go-agents"
)

// ITSupportTools returns a set of IT support tools.
func ITSupportTools() []*goagents.Tool {
	return []*goagents.Tool{
		{
			Name:        "GetCPUUsage",
			Description: "Get current CPU usage percentage",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: getCPUUsage,
		},
		{
			Name:        "GetMemoryUsage",
			Description: "Get current memory usage information",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: getMemoryUsage,
		},
		{
			Name:        "GetDiskSpace",
			Description: "Get disk space usage",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: getDiskSpace,
		},
		{
			Name:        "GetSystemInfo",
			Description: "Get general system information",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: getSystemInfo,
		},
		{
			Name:        "PingHost",
			Description: "Ping a remote host to test connectivity",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"host": map[string]interface{}{
						"type":        "string",
						"description": "Hostname or IP address to ping",
					},
					"count": map[string]interface{}{
						"type":        "string",
						"description": "Number of ping attempts (default: 4)",
					},
				},
				"required": []string{"host"},
			},
			Handler: pingHost,
		},
		{
			Name:        "CheckServiceStatus",
			Description: "Check if a service is running",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"service": map[string]interface{}{
						"type":        "string",
						"description": "Service name to check",
					},
				},
				"required": []string{"service"},
			},
			Handler: checkServiceStatus,
		},
		{
			Name:        "GetRunningProcesses",
			Description: "Get list of running processes",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"limit": map[string]interface{}{
						"type":        "string",
						"description": "Number of processes to show (default: 10)",
					},
				},
			},
			Handler: getRunningProcesses,
		},
		{
			Name:        "CheckNetworkStatus",
			Description: "Check network interface status",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: checkNetworkStatus,
		},
		{
			Name:        "ResolveDNS",
			Description: "Resolve a hostname to IP address",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"hostname": map[string]interface{}{
						"type":        "string",
						"description": "Hostname to resolve",
					},
				},
				"required": []string{"hostname"},
			},
			Handler: resolveDNS,
		},
		{
			Name:        "GetSystemDiagnostics",
			Description: "Get comprehensive system diagnostics",
			Parameters: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			},
			Handler: getSystemDiagnostics,
		},
	}
}

func getCPUUsage(ctx context.Context, args map[string]interface{}) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "top", "-l", "1", "-n", "0")
	} else {
		cmd = exec.CommandContext(ctx, "top", "-bn1")
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get CPU usage: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "CPU") {
			return strings.TrimSpace(line), nil
		}
	}

	return string(output), nil
}

func getMemoryUsage(ctx context.Context, args map[string]interface{}) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "vm_stat")
	} else {
		cmd = exec.CommandContext(ctx, "free", "-h")
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get memory usage: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

func getDiskSpace(ctx context.Context, args map[string]interface{}) (string, error) {
	cmd := exec.CommandContext(ctx, "df", "-h")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get disk space: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

func getSystemInfo(ctx context.Context, args map[string]interface{}) (string, error) {
	cmd := exec.CommandContext(ctx, "uname", "-a")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get system info: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

func pingHost(ctx context.Context, args map[string]interface{}) (string, error) {
	host, ok := args["host"].(string)
	if !ok || host == "" {
		return "", fmt.Errorf("host parameter is required")
	}

	count := "4"
	if c, ok := args["count"].(string); ok && c != "" {
		count = c
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		cmd = exec.CommandContext(ctx, "ping", "-c", count, host)
	} else {
		cmd = exec.CommandContext(ctx, "ping", "-n", count, host)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), nil // Return output even on error (ping failed)
	}

	return strings.TrimSpace(string(output)), nil
}

func checkServiceStatus(ctx context.Context, args map[string]interface{}) (string, error) {
	service, ok := args["service"].(string)
	if !ok || service == "" {
		return "", fmt.Errorf("service parameter is required")
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "launchctl", "list")
	} else {
		cmd = exec.CommandContext(ctx, "systemctl", "status", service)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("Service %s may not be running: %s", service, string(output)), nil
	}

	if runtime.GOOS == "darwin" {
		if strings.Contains(string(output), service) {
			return fmt.Sprintf("Service %s is running", service), nil
		}
		return fmt.Sprintf("Service %s is not found", service), nil
	}

	return strings.TrimSpace(string(output)), nil
}

func getRunningProcesses(ctx context.Context, args map[string]interface{}) (string, error) {
	limit := "10"
	if l, ok := args["limit"].(string); ok && l != "" {
		limit = l
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "ps", "aux")
	} else {
		cmd = exec.CommandContext(ctx, "ps", "aux", "--sort=-%cpu")
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get processes: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	var limitInt int
	fmt.Sscanf(limit, "%d", &limitInt)
	if limitInt > 0 && len(lines) > limitInt+1 {
		lines = lines[:limitInt+1] // +1 for header
	}

	return strings.Join(lines, "\n"), nil
}

func checkNetworkStatus(ctx context.Context, args map[string]interface{}) (string, error) {
	cmd := exec.CommandContext(ctx, "ifconfig")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Try ip addr on Linux
		cmd = exec.CommandContext(ctx, "ip", "addr")
		output, err = cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("failed to get network status: %w", err)
		}
	}

	return strings.TrimSpace(string(output)), nil
}

func resolveDNS(ctx context.Context, args map[string]interface{}) (string, error) {
	hostname, ok := args["hostname"].(string)
	if !ok || hostname == "" {
		return "", fmt.Errorf("hostname parameter is required")
	}

	cmd := exec.CommandContext(ctx, "nslookup", hostname)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), nil
	}

	return strings.TrimSpace(string(output)), nil
}

func getSystemDiagnostics(ctx context.Context, args map[string]interface{}) (string, error) {
	var sb strings.Builder

	sb.WriteString("=== SYSTEM DIAGNOSTICS ===\n\n")

	// System Info
	if info, err := getSystemInfo(ctx, nil); err == nil {
		sb.WriteString("--- System Info ---\n")
		sb.WriteString(info)
		sb.WriteString("\n\n")
	}

	// CPU
	if cpu, err := getCPUUsage(ctx, nil); err == nil {
		sb.WriteString("--- CPU Usage ---\n")
		sb.WriteString(cpu)
		sb.WriteString("\n\n")
	}

	// Memory
	if mem, err := getMemoryUsage(ctx, nil); err == nil {
		sb.WriteString("--- Memory Usage ---\n")
		sb.WriteString(mem)
		sb.WriteString("\n\n")
	}

	// Disk
	if disk, err := getDiskSpace(ctx, nil); err == nil {
		sb.WriteString("--- Disk Space ---\n")
		sb.WriteString(disk)
		sb.WriteString("\n\n")
	}

	sb.WriteString("=== END DIAGNOSTICS ===")

	return sb.String(), nil
}
