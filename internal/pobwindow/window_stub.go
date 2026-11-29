//go:build !windows && (!linux || !cgo)

package pobwindow

import "context"

func startWindow(context.Context, windowTarget, bool, *WindowHandle) (*WindowHandle, error) {
	return nil, unsupportedWindow()
}

func closeWindow(context.Context, WindowHandle) error { return unsupportedWindow() }
func minimizeWindow(context.Context, WindowHandle)    {}

func unsupportedWindow() error {
	return &BridgeError{"WINDOW_UNSUPPORTED", "Запуск окна PoB доступен на Windows и на Linux через Wine/X11"}
}
