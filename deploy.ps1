$ErrorActionPreference = 'Stop'
$runtime = ''
$setup = @()
for ($i = 0; $i -lt $args.Count; $i++) {
    if ($args[$i] -eq '--runtime') {
        $runtime = $args[++$i]
        if ($runtime -cnotin 'docker','podman') { throw 'Expected --runtime docker|podman' }
    } else {
        $setup += $args[$i]
    }
}

function Test-EngineCommand {
    param($Engine)
    if (!(Get-Command $Engine -CommandType Application -ErrorAction SilentlyContinue)) { return $false }
    & $Engine @args *> $null
    return $LASTEXITCODE -eq 0
}

function Invoke-StellaweftCompose {
    if ($runtime -eq 'podman' -and $standalone) {
        & podman-compose @args
    } else {
        & $runtime compose @args
    }
    if ($LASTEXITCODE -ne 0) { throw "$runtime Compose $($args[0]) failed" }
}

$original = @{}
foreach ($key in 'STELLAWEFT_CONFIG','STELLAWEFT_BIND','STELLAWEFT_UID','STELLAWEFT_GID','STELLAWEFT_TAG') {
    $original[$key] = [Environment]::GetEnvironmentVariable($key)
}
Push-Location -LiteralPath $PSScriptRoot
try {
    $config = 'stellaweft.docker.yaml'
    $example = 'stellaweft.docker.example.yaml'
    if (Test-Path "deploy/$example" -PathType Leaf) { $example = "deploy/$example" }
    $existing = (Test-Path $config -PathType Leaf) -and (Test-Path data/stellaweft.db -PathType Leaf)
    if ($existing) {
        if ($setup.Count) { throw 'Existing instance. Run without setup flags.' }
        if (Test-Path .env) {
            $saved = Get-Content .env | Where-Object { $_ -cmatch '^STELLAWEFT_RUNTIME=' }
            if ($saved) {
                $saved = $saved -replace '^STELLAWEFT_RUNTIME=', ''
                if ($saved.Count -ne 1 -or $saved -cnotin 'docker','podman') { throw 'Invalid STELLAWEFT_RUNTIME in .env' }
                if ($runtime -and $runtime -ne $saved) { throw "Existing instance uses $saved. Stop it before migrating." }
                $runtime = $saved
            }
        }
    } elseif ((Test-Path $config) -and ($setup.Count -or (Get-FileHash $config).Hash -ne (Get-FileHash $example).Hash)) {
        throw "Preserving existing $config. Use a clean directory for new settings."
    } elseif ((Test-Path stellaweft.yaml) -or (Test-Path data/stellaweft.db) -or (Test-Path .env)) {
        throw 'Existing data or local settings detected. Check docs/deployment.md before setup.'
    }

    $standalone = $false
    $dockerReady = $runtime -ne 'podman' -and (Test-EngineCommand docker compose version) -and (Test-EngineCommand docker info)
    $podmanReady = $false
    if ($runtime -ne 'docker' -and (!$dockerReady -or $existing) -and (Test-EngineCommand podman info)) {
        $podmanReady = Test-EngineCommand podman compose version
        if (!$podmanReady) {
            $standalone = Test-EngineCommand podman-compose version
            $podmanReady = $standalone
        }
    }
    if ($dockerReady -and $podmanReady) {
        $runtime = 'docker'
        $dockerId = Invoke-StellaweftCompose ps -q stellaweft
        $runtime = 'podman'
        $podmanId = Invoke-StellaweftCompose ps -q stellaweft
        if ([bool]$dockerId -eq [bool]$podmanId) { throw 'Cannot identify existing instance. Specify --runtime docker|podman.' }
        if ($dockerId) { $runtime = 'docker' }
    } elseif ($dockerReady) { $runtime = 'docker' }
    elseif ($podmanReady) { $runtime = 'podman' }
    else { throw "No working $runtime Compose runtime." }
    Write-Host "Using $runtime Compose"
    foreach ($dir in 'data','credentials','backups','logs') {
        if (!(Test-Path $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
        $item = Get-Item -Force -LiteralPath $dir
        if (!$item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw "Unsafe directory $dir" }
    }
    $pull = @()
    if ($runtime -eq 'docker') { $pull = @('--pull=never') }
    if (!$existing) {
        if (!$env:STELLAWEFT_TAG) {
            if ((Get-Content docker-compose.yml -Raw) -notmatch '\$\{STELLAWEFT_TAG:-([^}]+)\}') { throw 'Missing image tag' }
            $env:STELLAWEFT_TAG = $Matches[1]
        }
        if ($env:STELLAWEFT_TAG -match '[^a-zA-Z0-9_.-]') { throw 'Invalid image tag' }
        $env:STELLAWEFT_UID = '1000'
        $env:STELLAWEFT_GID = '1000'
        $env:STELLAWEFT_CONFIG = "./$example"
    }
    Invoke-StellaweftCompose pull stellaweft
    if (!$existing) {
        $bind = Invoke-StellaweftCompose run @pull --rm -T --no-deps -v ./credentials:/app/credentials stellaweft setup-compose @setup
        if ($bind.Count -ne 1 -or $bind -notin '127.0.0.1','0.0.0.0') { throw 'Unexpected bind address from setup' }
        if ($bind -eq '0.0.0.0') { Write-Warning 'HTTP on all interfaces exposes credentials and content.' }
        $env:STELLAWEFT_BIND = $bind
        $env:STELLAWEFT_CONFIG = $null
        $settings = "STELLAWEFT_UID=1000`nSTELLAWEFT_GID=1000`nSTELLAWEFT_BIND=$bind`nSTELLAWEFT_TAG=$env:STELLAWEFT_TAG`nSTELLAWEFT_RUNTIME=$runtime`n"
        New-Item -Path .env -ItemType File -Value $settings | Out-Null
        if (!(Test-Path $config)) { Move-Item "data/$config" $config }
    }
    Invoke-StellaweftCompose up -d @pull
} finally {
    foreach ($key in $original.Keys) { [Environment]::SetEnvironmentVariable($key, $original[$key]) }
    Pop-Location
}
