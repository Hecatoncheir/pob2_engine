$ErrorActionPreference = 'Stop'
$target = $env:POB2_WINDOW_EXE
$name = [IO.Path]::GetFileNameWithoutExtension($target)
$session = [Diagnostics.Process]::GetCurrentProcess().SessionId
$windows = @()
$restart = $env:POB2_WINDOW_RESTART -eq '1'
$names = if ($restart) { @($name) } else { @($name, 'Path of Building-PoE2', 'Path{space}of{space}Building-PoE2') | Select-Object -Unique }
$processes = $names | ForEach-Object { [Diagnostics.Process]::GetProcessesByName($_) }
foreach ($process in $processes) {
    try {
        if ($process.HasExited -or $process.SessionId -ne $session) { continue }
        $path = $process.MainModule.FileName
        if (!$path) { exit 3 }
        if ([string]::Equals($path, $target, [StringComparison]::OrdinalIgnoreCase)) {
            $windows += $process
        } elseif (!$restart) {
            exit 6
        }
    } catch {
        if (!$process.HasExited) { exit 3 }
    }
}
if ($windows.Count -gt 0 -and !$restart) { exit 5 }
if ($env:POB2_WINDOW_PROBE -eq '1') { exit 0 }
if ($windows.Count -gt 1) { exit 3 }
if ($windows.Count -eq 1) { Close-PobWindow $windows[0] }
try {
    $launch = $env:POB2_LAUNCH_EXE
    $started = Start-Process -FilePath $launch -WorkingDirectory ([IO.Path]::GetDirectoryName($launch)) -WindowStyle Minimized -PassThru
    @{pid = $started.Id; started = $started.StartTime.ToUniversalTime().Ticks} | ConvertTo-Json -Compress
} catch {
    exit 4
}
exit 0
