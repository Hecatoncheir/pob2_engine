$ErrorActionPreference = 'Stop'
try {
    $window = [Diagnostics.Process]::GetProcessById([int]$env:POB2_WINDOW_PID)
} catch [ArgumentException] {
    exit 0
}
try {
    if ($window.HasExited -or $window.StartTime.ToUniversalTime().Ticks -ne [long]$env:POB2_WINDOW_STARTED) { exit 0 }
    if (![string]::Equals($window.MainModule.FileName, $env:POB2_WINDOW_EXE, [StringComparison]::OrdinalIgnoreCase)) { exit 0 }
} catch {
    if ($window.HasExited) { exit 0 }
    exit 3
}
