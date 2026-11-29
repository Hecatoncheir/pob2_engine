try {
    $timer = [Diagnostics.Stopwatch]::StartNew()
    $minimizeWithoutActivation = 7
    while (!$window.HasExited -and $timer.ElapsedMilliseconds -lt 5000) {
        $window.Refresh()
        if ($window.MainWindowHandle -ne [IntPtr]::Zero) {
            Show-PobWindow $window.MainWindowHandle $minimizeWithoutActivation
            break
        }
        Start-Sleep -Milliseconds 50
    }
} catch {}
exit 0
