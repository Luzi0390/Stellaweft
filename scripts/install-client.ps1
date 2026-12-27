param([string]$Tag)

$ErrorActionPreference = 'Stop'
$base = 'https://github.com/Luzi0390/Stellaweft/releases'
if ($args.Count) { throw 'Usage: install-client.ps1 [vX.Y.Z]' }
if (!$PSBoundParameters.ContainsKey('Tag')) {
    $Tag = (Invoke-RestMethod -Uri 'https://api.github.com/repos/Luzi0390/Stellaweft/releases/latest' -TimeoutSec 30).tag_name
}
if ($Tag -cnotmatch '\Av[0-9]+\.[0-9]+\.[0-9]+\z') { throw 'Expected a tag like v1.2.3' }
$url = "$base/download/$Tag"

if ($env:OS -ne 'Windows_NT') { throw 'Use install-client.sh on Linux or macOS' }
$cpu = $env:PROCESSOR_ARCHITEW6432
if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw 'Unsupported architecture' }
}

$asset = "stellaweft-client-windows-$arch.exe"
$dir = Join-Path (Get-Location).ProviderPath '.stellaweft'
$target = Join-Path $dir 'stellaweft-client.exe'
$folder = [IO.Directory]::CreateDirectory($dir)
if ($folder.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "Refusing reparse point: $dir" }
if (Test-Path -LiteralPath $target) { throw "Already exists: $target" }

$stage = Join-Path $dir ([IO.Path]::GetRandomFileName())
$tmp = Join-Path $stage 'client'
$sums = Join-Path $stage 'SHA256SUMS'
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    Invoke-WebRequest -UseBasicParsing -Uri "$url/SHA256SUMS" -OutFile $sums
    $pattern = '^([0-9a-fA-F]{64}) [ *]' + [regex]::Escape($asset) + '$'
    $entries = @(Select-String -LiteralPath $sums -CaseSensitive -Pattern $pattern)
    if ($entries.Count -ne 1) { throw "Expected one checksum for $asset" }
    Invoke-WebRequest -UseBasicParsing -Uri "$url/$asset" -OutFile $tmp
    $actual = (Get-FileHash -LiteralPath $tmp -Algorithm SHA256).Hash
    if ($actual -ne $entries[0].Matches[0].Groups[1].Value) { throw "SHA256 verification failed for $asset" }
    [IO.File]::Move($tmp, $target)
    Write-Output "Installed $target"
} finally {
    [IO.File]::Delete($tmp)
    [IO.File]::Delete($sums)
    [IO.Directory]::Delete($stage)
}
