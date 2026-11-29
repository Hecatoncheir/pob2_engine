package pobwindow

import (
	"context"
	"errors"
	"path/filepath"
	"time"
)

type WindowHandle struct {
	Directory  string `json:"directory"`
	Executable string `json:"executable"`
	PID        int    `json:"pid"`
	Started    int64  `json:"started,omitempty"`
	Owner      string `json:"owner,omitempty"`
}

type WindowLaunch struct {
	Window *WindowHandle `json:"window,omitempty"`
	Error  *BridgeError  `json:"error,omitempty"`
}

type windowTarget struct {
	state, directory, executable string
}

func LaunchWindow(ctx context.Context, state, directory string, restart bool, owned *WindowHandle) (WindowLaunch, error) {
	target, err := selectWindow(state, directory)
	if err != nil {
		return WindowLaunch{}, err
	}
	window, err := startWindow(ctx, target, restart, owned)
	if err != nil {
		return WindowLaunch{}, err
	}
	result := WindowLaunch{Window: window}
	if err := awaitWindowBridge(ctx, target, window == nil); err != nil {
		var bridge *BridgeError
		if !errors.As(err, &bridge) {
			bridge = &BridgeError{"BRIDGE_NOT_RUNNING", err.Error()}
		}
		result.Error = bridge
		return result, nil
	}
	if window != nil {
		minimizeWindow(ctx, *window)
	}
	return result, nil
}

func CloseWindow(ctx context.Context, window WindowHandle) error {
	target, err := selectWindow("", window.Directory)
	if err != nil {
		return err
	}
	if installationKey(target.executable) != installationKey(window.Executable) || window.PID < 1 {
		return &BridgeError{"APP_PATH_MISMATCH", "Окно не принадлежит выбранной установке PoB"}
	}
	return closeWindow(ctx, window)
}

func selectWindow(state, directory string) (windowTarget, error) {
	root := resolveInstallation(directory)
	if root == "" {
		return windowTarget{}, &BridgeError{"ENGINE_NOT_CONFIGURED", "Выберите каталог оригинального приложения Path of Building для PoE 2"}
	}
	executable, _ := findExecutable(root)
	executable, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return windowTarget{}, err
	}
	return windowTarget{state: state, directory: root, executable: executable}, nil
}

func awaitWindowBridge(ctx context.Context, target windowTarget, alreadyOpen bool) error {
	limit := 45 * time.Second
	if alreadyOpen {
		limit = 5 * time.Second
	}
	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		client, err := Dial(wait, target.state, target.directory)
		if err == nil {
			return client.Close()
		}
		var bridge *BridgeError
		if alreadyOpen && errors.As(err, &bridge) && bridge.Code == "APP_PATH_MISMATCH" {
			return err
		}
		select {
		case <-wait.Done():
			return err
		case <-ticker.C:
		}
	}
}

func windowClosePending() error {
	return &BridgeError{"WINDOW_CLOSE_PENDING", "PoB ещё открыт. Сохраните сборку и завершите закрытие в PoB."}
}
