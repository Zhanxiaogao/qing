$ErrorActionPreference = "Stop"
$existing = Get-AppxPackage -Name "qing.Desktop" -ErrorAction SilentlyContinue
if ($existing) {
    $existing | Remove-AppxPackage
    Write-Output "Unregistered qing.Desktop"
} else {
    Write-Output "qing.Desktop is not registered"
}
