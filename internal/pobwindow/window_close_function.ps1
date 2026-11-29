function Close-PobWindow($window) {
    try {
        if (!$window.HasExited -and $window.CloseMainWindow()) {
            if ($window.WaitForExit(1000)) { return }
            try {
                $window.Refresh()
                $restore = 9
                Show-PobWindow $window.MainWindowHandle $restore
            } catch {}
            [void]$window.WaitForExit(44000)
        }
    } catch {
        if (!$window.HasExited) { exit 2 }
    }
    if (!$window.HasExited) { exit 2 }
}
