#Requires -Version 5.1
<#
.SYNOPSIS
  Sign a JellyGit Work Connect release using JellyGit's CA-issued certificate.
.DESCRIPTION
  Run on a trusted Windows signing workstation. The code-signing private key
  stays in a hardware token/HSM or Windows certificate provider, never GitHub.
  Refuses to distribute output unless Authenticode and SignTool verify.
.EXAMPLE
  .\Sign-WorkConnect.ps1 -InputExe .\JellyGit_Work_Connect_Windows_v0.8.3.exe -CertificateThumbprint "YOUR_CERT_THUMBPRINT"
#>
[CmdletBinding()]
param(
  [Parameter(Mandatory=$true)][string]$InputExe,
  [Parameter(Mandatory=$true)][string]$CertificateThumbprint,
  [string]$OutputDirectory = ".\signed-release",
  [string]$TimestampUrl = "http://timestamp.digicert.com",
  [string]$ExpectedPublisher = "",
  [string]$SignToolPath = ""
)
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
function Fail([string]$message) { throw $message }
$source = (Resolve-Path -LiteralPath $InputExe).Path
if ([IO.Path]::GetExtension($source).ToLowerInvariant() -ne ".exe") { Fail "Input must be an EXE" }
if ($source -notmatch 'JellyGit_Work_Connect_Windows_v[0-9]+\.[0-9]+\.[0-9]+\.exe$') {
  Fail "Unexpected Work Connect filename. Use the unmodified CI build artifact."
}
$thumb = ($CertificateThumbprint -replace '\s','').ToUpperInvariant()
if ($thumb -notmatch '^[0-9A-F]{40,64}$') { Fail "Invalid certificate thumbprint" }

# Search only personal signing stores. An installed trusted CA certificate
# without an accessible private key cannot sign a release.
$certificate = $null
$store = $null
foreach ($location in @("CurrentUser","LocalMachine")) {
  $candidate = Get-Item -LiteralPath "Cert:\$location\My\$thumb" -ErrorAction SilentlyContinue
  if ($candidate -and $candidate.HasPrivateKey) {
    $certificate = $candidate
    $store = $location
    break
  }
}
if (!$certificate) { Fail "Signing certificate with usable private key not found in My store. Connect hardware token and install its vendor software." }
if ($certificate.NotAfter -le (Get-Date)) { Fail "Signing certificate has expired" }
if ($certificate.NotBefore -gt (Get-Date)) { Fail "Signing certificate is not yet valid" }
$codeSigningOid = "1.3.6.1.5.5.7.3.3"
if (!(@($certificate.EnhancedKeyUsageList | ForEach-Object ObjectId) -contains $codeSigningOid)) {
  Fail "Certificate is not authorized for code signing"
}
if ($ExpectedPublisher -and $certificate.Subject -notlike "*$ExpectedPublisher*") {
  Fail "Certificate subject does not match expected publisher: $ExpectedPublisher"
}
if ($certificate.Issuer -eq $certificate.Subject) {
  Fail "Self-signed certificates are not accepted for employee distribution."
}

if (!$SignToolPath) {
  $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
  if ($cmd) { $SignToolPath = $cmd.Source }
}
if (!$SignToolPath) {
  $kitsRoot = Join-Path ${env:ProgramFiles(x86)} "Windows Kits\10\bin"
  if (Test-Path $kitsRoot) {
    $latest = Get-ChildItem -Path $kitsRoot -Filter signtool.exe -Recurse -File -ErrorAction SilentlyContinue |
      Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
      Sort-Object FullName -Descending |
      Select-Object -First 1
    if ($latest) { $SignToolPath = $latest.FullName }
  }
}
if ([string]::IsNullOrWhiteSpace($SignToolPath) -or !(Test-Path -LiteralPath $SignToolPath -PathType Leaf)) {
  Fail "SignTool.exe not found. Install Windows SDK Signing Tools or pass -SignToolPath."
}

$dir = [IO.Path]::GetFullPath($OutputDirectory)
[void](New-Item -ItemType Directory -Path $dir -Force)
$destination = Join-Path $dir ([IO.Path]::GetFileName($source))
if ($source -eq $destination) { Fail "Output must be separate from unsigned source" }
if (Test-Path -LiteralPath $destination) { Fail "Signed output already exists; use a fresh output directory" }

Copy-Item -LiteralPath $source -Destination $destination
try {
  $args = @("sign","/fd","SHA256","/tr",$TimestampUrl,"/td","SHA256","/sha1",$thumb)
  if ($store -eq "LocalMachine") { $args += "/sm" }
  $args += $destination
  & $SignToolPath @args
  if ($LASTEXITCODE -ne 0) { Fail "SignTool signing failed ($LASTEXITCODE)" }
  & $SignToolPath verify /pa /all /v $destination
  if ($LASTEXITCODE -ne 0) { Fail "Signed EXE failed trusted Authenticode verification ($LASTEXITCODE)" }
  $signature = Get-AuthenticodeSignature -LiteralPath $destination
  if ($signature.Status -ne 'Valid') { Fail "Authenticode signature not valid: $($signature.Status)" }
  if ($signature.SignerCertificate.Thumbprint -ne $certificate.Thumbprint) { Fail "Unexpected signer certificate" }
  $hash = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
  $manifest = Join-Path $dir "SHA256SUMS-signed.txt"
  Set-Content -LiteralPath $manifest -Value "$hash  $([IO.Path]::GetFileName($destination))" -Encoding ascii
  Write-Host "Verified signed release: $destination"
  Write-Host "Publisher: $($certificate.Subject)"
  Write-Host "Timestamp: $TimestampUrl"
  Write-Host "SHA256: $hash"
  Write-Host "Manifest: $manifest"
} catch {
  Remove-Item -LiteralPath $destination -Force -ErrorAction SilentlyContinue
  throw
}
