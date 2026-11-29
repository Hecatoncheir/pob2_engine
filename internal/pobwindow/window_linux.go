//go:build linux && cgo

package pobwindow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func startWindow(ctx context.Context, target windowTarget, restart bool, owned *WindowHandle) (*WindowHandle, error) {
	found, err := ControlWineWindow("check", filepath.Base(target.executable), "")
	if err != nil {
		return nil, &BridgeError{"WINDOW_DISPLAY_UNAVAILABLE", err.Error()}
	}
	if found && anotherInstallationRunning(ctx, target) {
		return nil, &BridgeError{"APP_PATH_MISMATCH", "Уже открыта другая установка PoB"}
	}
	if found && restart && !ownsWineWindow(target, owned) {
		return nil, &BridgeError{"WINDOW_OWNER_INVALID", "Закройте выбранное окно PoB вручную перед перезапуском Wine"}
	}
	if _, err := InstallBridge(target.state, target.directory, true); err != nil {
		return nil, err
	}
	if !found {
		return launchWine(ctx, target)
	}
	if !restart {
		return nil, nil
	}
	if err := CloseWindow(ctx, *owned); err != nil {
		return nil, err
	}
	return launchWine(ctx, target)
}

func ownsWineWindow(target windowTarget, owned *WindowHandle) bool {
	return owned != nil && owned.Executable == target.executable && owned.Directory == target.directory &&
		validWineOwner(owned.Owner) && wineLauncherRunning(*owned)
}

func anotherInstallationRunning(ctx context.Context, target windowTarget) bool {
	client, err := Dial(ctx, target.state, "")
	if err != nil {
		return false
	}
	defer client.Close()
	return !sameDirectory(client.directory, target.directory)
}

func launchWine(ctx context.Context, target windowTarget) (*WindowHandle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	prefix, err := WinePrefix(target.directory, "")
	if err != nil {
		return nil, err
	}
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	owner := hex.EncodeToString(token[:])
	wine := wineExecutable()
	if wine == "" {
		return nil, &BridgeError{"WINDOW_LAUNCH_FAILED", "В PATH не найден Wine"}
	}
	cmd := exec.Command(wine, "start", "/min", "/wait", "/unix", target.executable)
	cmd.Dir = filepath.Dir(target.executable)
	cmd.Env = append(os.Environ(), "WINEPREFIX="+prefix, "WAYLAND_DISPLAY=", wineOwnerVariable+"="+owner)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, &BridgeError{"WINDOW_LAUNCH_FAILED", "Не удалось запустить Wine: " + err.Error()}
	}
	go func() { _ = cmd.Wait() }()
	return &WindowHandle{Directory: target.directory, Executable: target.executable, PID: cmd.Process.Pid, Owner: owner}, nil
}

func closeWindow(ctx context.Context, window WindowHandle) error {
	if !validWineOwner(window.Owner) {
		return &BridgeError{"WINDOW_OWNER_INVALID", "Не удалось подтвердить владельца окна PoB"}
	}
	if !wineLauncherRunning(window) {
		return nil
	}
	name := filepath.Base(window.Executable)
	found, err := ControlWineWindow("close", name, window.Owner)
	if (err != nil || !found) && wineLauncherRunning(window) {
		return windowClosePending()
	}
	if waitWineLauncher(ctx, window, time.Second) {
		return nil
	}
	_, _ = ControlWineWindow("restore", name, window.Owner)
	if !waitWineLauncher(ctx, window, 44*time.Second) {
		return windowClosePending()
	}
	return nil
}

func validWineOwner(owner string) bool {
	_, err := hex.DecodeString(owner)
	return err == nil && len(owner) == 48
}

func wineLauncherRunning(window WindowHandle) bool {
	return processOwnsWindow(filepath.Join("/proc", strconv.Itoa(window.PID)), window.Owner)
}

func waitWineLauncher(ctx context.Context, window WindowHandle, timeout time.Duration) bool {
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for wineLauncherRunning(window) {
		select {
		case <-wait.Done():
			return false
		case <-ticker.C:
		}
	}
	return true
}

func minimizeWindow(_ context.Context, window WindowHandle) {
	_, _ = ControlWineWindow("minimize", filepath.Base(window.Executable), window.Owner)
}
