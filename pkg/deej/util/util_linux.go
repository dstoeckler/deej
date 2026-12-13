package util

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func getCurrentWindowProcessNames() ([]string, error) {
	socket := os.Getenv("NIRI_SOCKET")
	if socket == "" {
		return nil, errors.New("NIRI_SOCKET is not set")
	}

	const timeout = 250 * time.Millisecond
	conn, err := net.DialTimeout("unix", socket, timeout)
	if err != nil {
		return nil, fmt.Errorf("connect to niri: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(conn, "\"FocusedWindow\"\n"); err != nil {
		return nil, fmt.Errorf("request focused window from niri: %w", err)
	}

	var reply struct {
		Ok *struct {
			FocusedWindow *struct {
				AppID string `json:"app_id"`
				PID   int    `json:"pid"`
			}
		}
		Err *string
	}
	if err := json.NewDecoder(io.LimitReader(conn, 64<<10)).Decode(&reply); err != nil {
		return nil, fmt.Errorf("read focused window from niri: %w", err)
	}
	if reply.Err != nil {
		return nil, fmt.Errorf("niri focused window: %s", *reply.Err)
	}
	if reply.Ok == nil || reply.Ok.FocusedWindow == nil {
		return nil, nil
	}

	window := reply.Ok.FocusedWindow
	var names []string
	if window.PID > 0 {
		process := fmt.Sprintf("/proc/%d", window.PID)
		if executable, err := os.Readlink(filepath.Join(process, "exe")); err == nil {
			names = append(names, filepath.Base(executable))
		}
		if name, err := os.ReadFile(filepath.Join(process, "comm")); err == nil {
			if processName := strings.TrimSpace(string(name)); processName != "" {
				names = append(names, processName)
			}
		}
	}
	if window.AppID != "" {
		names = append(names, window.AppID)
	}
	return names, nil
}
