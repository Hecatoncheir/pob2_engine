package pobwindow

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
)

//go:embed window_api.ps1
var windowAPI string

//go:embed window_close_function.ps1
var windowCloseFunction string

//go:embed window_start.ps1
var windowStart string

//go:embed window_identity.ps1
var windowIdentity string

//go:embed window_close.ps1
var windowClose string

//go:embed window_minimize.ps1
var windowMinimize string

func startWindow(ctx context.Context, target windowTarget, restart bool, _ *WindowHandle) (*WindowHandle, error) {
	executable, _ := findExecutable(target.directory)
	restartFlag := "0"
	if restart {
		restartFlag = "1"
	}
	env := []string{"POB2_WINDOW_EXE=" + target.executable, "POB2_LAUNCH_EXE=" + executable, "POB2_WINDOW_RESTART=" + restartFlag}
	script := windowAPI + windowCloseFunction + windowStart
	_, err := runWindowScript(ctx, script, append(env, "POB2_WINDOW_PROBE=1"))
	if err != nil && exitStatus(err) != 5 {
		return nil, windowLaunchError(err)
	}
	if _, err := InstallBridge(target.state, target.directory, true); err != nil {
		return nil, err
	}
	data, err := runWindowScript(ctx, script, append(env, "POB2_WINDOW_PROBE=0"))
	if exitStatus(err) == 5 {
		return nil, nil
	}
	if err != nil {
		return nil, windowLaunchError(err)
	}
	var owner WindowHandle
	if err := json.Unmarshal(data, &owner); err != nil || owner.PID < 1 || owner.Started <= 0 {
		return nil, &BridgeError{"WINDOW_LAUNCH_FAILED", "Не удалось определить запущенное окно PoB"}
	}
	owner.Directory, owner.Executable = target.directory, target.executable
	return &owner, nil
}

func runWindowScript(ctx context.Context, script string, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), env...)
	return cmd.Output()
}

func exitStatus(err error) int {
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return exited.ExitCode()
	}
	return -1
}

func windowLaunchError(err error) error {
	switch exitStatus(err) {
	case 2:
		return windowClosePending()
	case 6:
		return &BridgeError{"APP_PATH_MISMATCH", "Уже открыта другая установка PoB"}
	default:
		return &BridgeError{"WINDOW_LAUNCH_FAILED", "Не удалось запустить выбранный PoB"}
	}
}

func windowEnvironment(window WindowHandle) []string {
	return []string{
		"POB2_WINDOW_EXE=" + window.Executable,
		"POB2_WINDOW_PID=" + strconv.Itoa(window.PID),
		"POB2_WINDOW_STARTED=" + strconv.FormatInt(window.Started, 10),
	}
}

func closeWindow(ctx context.Context, window WindowHandle) error {
	if window.Started <= 0 {
		return &BridgeError{"WINDOW_OWNER_INVALID", "Не удалось подтвердить владельца окна PoB"}
	}
	_, err := runWindowScript(ctx, windowAPI+windowCloseFunction+windowIdentity+windowClose, windowEnvironment(window))
	if exitStatus(err) == 2 {
		return windowClosePending()
	}
	return err
}

func minimizeWindow(ctx context.Context, window WindowHandle) {
	_, _ = runWindowScript(ctx, windowAPI+windowIdentity+windowMinimize, windowEnvironment(window))
}
