function Show-PobWindow($handle, $command) {
    Add-Type -Name PobWindow -Namespace Pob -MemberDefinition @'
    [System.Runtime.InteropServices.DllImport("user32.dll")]
    public static extern bool ShowWindowAsync(System.IntPtr window, int command);
'@
    [void][Pob.PobWindow]::ShowWindowAsync($handle, $command)
}
