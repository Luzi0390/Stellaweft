$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$json = $args -ccontains '--json'
$result = [ordered]@{
    status = 'unknown'; runtime = 'unknown'; architecture = 'unknown'; image = 'unknown'
    version = 'unknown'; port = 'unknown'; health = 'unknown'; web = 'unknown'; detail = ''
}

function Stop-Deployment($Message) {
    $result.detail = $Message
    throw $Message
}

function Invoke-Engine($Engine) {
    # Windows PowerShell may treat native stderr (including Compose warnings) as errors
    $ErrorActionPreference = 'Continue'
    & $Engine @args 2>$null
}

function Test-EngineCommand($Engine) {
    if (!(Get-Command $Engine -CommandType Application -ErrorAction SilentlyContinue)) { return $false }
    Invoke-Engine $Engine @args | Out-Null
    return $LASTEXITCODE -eq 0
}

function Invoke-StellaweftCompose {
    if ($runtime -eq 'podman' -and $standalone) {
        Invoke-Engine podman-compose @args
    } else {
        Invoke-Engine $runtime compose @args
    }
}

function Get-ContainerId {
    $id = Invoke-StellaweftCompose ps -a -q stellaweft
    if ($LASTEXITCODE) {
        $id = Invoke-StellaweftCompose ps -a -q
        if ($LASTEXITCODE) { $id = Invoke-StellaweftCompose ps -q }
    }
    if ($LASTEXITCODE -or ($id -and ($id.Count -ne 1 -or $id -cnotmatch '^[0-9a-f]{12,64}$'))) {
        Stop-Deployment 'Cannot identify a unique Compose container.'
    }
    return $id
}

function Get-LocalImageId {
    $info = Invoke-Engine $runtime image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}}' $image
    if ($LASTEXITCODE -or $info.Count -ne 1 -or $info -cnotmatch '^(linux/(?:amd64|arm64)) (?:sha256:)?([a-f0-9]{64})$') {
        Stop-Deployment 'Cannot verify the local image. Check the image name and local storage.'
    }
    if ($Matches[1] -ne $result.architecture) { Stop-Deployment 'Image architecture does not match the runtime.' }
    return $Matches[2]
}

function Write-DeploymentStatus {
    if ($json) { $result | ConvertTo-Json -Compress }
    else { [pscustomobject]$result | Format-List | Out-Host }
}

$original = @{}
foreach ($key in 'CONFIG','BIND','UID','GID','TAG','REPOSITORY','PORT','PULL_POLICY') {
    $original["STELLAWEFT_$key"] = [Environment]::GetEnvironmentVariable("STELLAWEFT_$key")
}
Push-Location -LiteralPath $PSScriptRoot
try {
    $runtime = $version = $image = $mode = ''
    $publicUrl = 'the public URL'
    $offline = $false
    $setup = @()
    $seen = @{}
    for ($i = 0; $i -lt $args.Count; $i++) {
        $flag = $args[$i]
        $inline = $flag -cmatch '^(--project|--public-url)=(.*)$'
        if ($inline) { $flag = $Matches[1]; $value = $Matches[2] }
        if ($seen[$flag]) { Stop-Deployment 'Duplicate option.' }
        $seen[$flag] = $true
        if ($flag -cin '--project','--public-url','--runtime','--image','--version') {
            if (!$inline) { $value = $args[++$i] }
            if (!$value -or $value -match '^--|[\r\n]') { Stop-Deployment 'Missing or invalid option value.' }
        }
        switch -CaseSensitive ($flag) {
            '--runtime' {
                if ($value -cnotin 'docker','podman') { Stop-Deployment 'Expected --runtime docker|podman.' }
                $runtime = $value
            }
            '--version' { $version = $value }
            '--image' { $image = $value }
            '--project' { $setup += $flag,$value }
            '--public-url' { $publicUrl = $value; $setup += $flag,$value }
            '--allow-http' { $setup += $flag }
            '--offline' { $offline = $true }
            '--status' { $mode = 'status' }
            '--check' { $mode = 'check' }
            '--json' {}
            '--upgrade' { Stop-Deployment 'Automatic upgrades are not supported. See docs/deployment.md.' }
            default { Stop-Deployment 'Unknown deployment option.' }
        }
    }
    $semver = '^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$'
    $repositoryPattern = '(?:[a-z0-9][a-z0-9.-]*(?::[0-9]{1,5})?/)?(?:[a-z0-9][a-z0-9._-]*/)*[a-z0-9][a-z0-9._-]*'
    $tagPattern = '[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}'
    $referencePattern = "^($repositoryPattern)(?::($tagPattern)|@sha256:([0-9a-f]{64}))$"
    if (($json -and !$mode) -or ($seen['--status'] -and $seen['--check']) -or ($mode -and $setup.Count)) {
        Stop-Deployment 'Use --check or --status with optional --json and no setup flags.'
    }
    if (($version -and ($image -or $version -cnotmatch $semver)) -or ($image -and $image -cnotmatch $referencePattern)) {
        Stop-Deployment 'Expected either --version X.Y.Z or --image REGISTRY/IMAGE:TAG or REGISTRY/IMAGE@sha256:DIGEST.'
    }

    if ($mode -eq 'status' -and ($version -or $image)) { Stop-Deployment 'Status reports the deployed image.' }
    $config = 'stellaweft.docker.yaml'
    $example = 'stellaweft.docker.example.yaml'
    if (Test-Path "deploy/$example" -PathType Leaf) { $example = "deploy/$example" }
    $existing = (Test-Path $config -PathType Leaf) -and (Test-Path data/stellaweft.db -PathType Leaf)
    $saved = @{}
    if ($existing) {
        if ($setup.Count -or $version -or $image) { Stop-Deployment 'Existing instance. Run without setup or image flags.' }
        if (Test-Path .env -PathType Leaf) {
            foreach ($line in Get-Content .env) {
                if ($line -cmatch '^STELLAWEFT_(RUNTIME|REPOSITORY|TAG|IMAGE_ID|PORT)=(.*)$') {
                    if ($saved.ContainsKey($Matches[1])) { Stop-Deployment 'Duplicate setting in .env.' }
                    $saved[$Matches[1]] = $Matches[2]
                }
            }
        }
        if ($saved.ContainsKey('RUNTIME')) {
            if ($saved.RUNTIME -cnotin 'docker','podman') { Stop-Deployment 'Invalid STELLAWEFT_RUNTIME in .env.' }
            if ($runtime -and $runtime -ne $saved.RUNTIME) { Stop-Deployment 'Runtime differs from the saved instance.' }
            $runtime = $saved.RUNTIME
        }
        foreach ($key in $original.Keys) { [Environment]::SetEnvironmentVariable($key, $null) }
    } elseif ((Test-Path $config) -and ($setup.Count -or (Get-FileHash $config).Hash -ne (Get-FileHash $example).Hash)) {
        Stop-Deployment 'Preserving existing configuration. Use a clean directory for new settings.'
    } elseif ((Test-Path stellaweft.yaml) -or (Test-Path data/stellaweft.db) -or (Test-Path .env) -or
              (Test-Path data/stellaweft.docker.yaml) -or (Test-Path data/owner.token) -or (Test-Path data/admin.token) -or (Test-Path credentials/admin.token) -or (Test-Path credentials/owner.token)) {
        Stop-Deployment 'Existing data or settings detected. Check docs/deployment.md before setup.'
    }
    $port = $env:STELLAWEFT_PORT
    if ($existing) { $port = $saved.PORT }
    if (!$port) { $port = '38193' }
    if ($port -notmatch '^[1-9][0-9]{0,4}$' -or [int]$port -gt 65535) { Stop-Deployment 'Invalid STELLAWEFT_PORT.' }
    $result.port = [int]$port
    $env:STELLAWEFT_PORT = $port
    $env:STELLAWEFT_CONFIG = $null
    $env:STELLAWEFT_PULL_POLICY = 'never'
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
        $dockerId = Get-ContainerId
        $runtime = 'podman'
        $podmanId = Get-ContainerId
        if ([bool]$dockerId -eq [bool]$podmanId) { Stop-Deployment 'Cannot identify existing instance. Specify --runtime docker|podman.' }
        if ($dockerId) { $runtime = 'docker' }
    } elseif ($dockerReady) { $runtime = 'docker' }
    elseif ($podmanReady) { $runtime = 'podman' }
    else { Stop-Deployment 'No working Compose runtime. Check Docker or Podman and Compose.' }
    $result.runtime = $runtime
    $format = '{{.OSType}}/{{.Architecture}}'
    if ($runtime -eq 'podman') { $format = '{{.Host.OS}}/{{.Host.Arch}}' }
    $arch = Invoke-Engine $runtime info --format $format
    if (!$LASTEXITCODE -and $arch.Count -eq 1) {
        switch ($arch) {
            { $_ -in 'linux/amd64','linux/x86_64' } { $result.architecture = 'linux/amd64' }
            { $_ -in 'linux/arm64','linux/aarch64' } { $result.architecture = 'linux/arm64' }
        }
    }
    if (!$existing -and !(Test-Path $example -PathType Leaf)) { Stop-Deployment 'Missing example configuration.' }
    foreach ($dir in 'data','credentials','backups','logs') {
        if (Test-Path $dir) {
            $item = Get-Item -Force -LiteralPath $dir
            if (!$item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) { Stop-Deployment "Unsafe directory $dir." }
        }
    }
    if (!$existing) { $env:STELLAWEFT_CONFIG = "./$example" }
    Invoke-StellaweftCompose config | Out-Null
    if ($LASTEXITCODE) { Stop-Deployment 'Invalid Compose configuration.' }
    $id = Get-ContainerId
    if ($id -and !$existing) { Stop-Deployment 'Compose container exists without matching local settings. Check the project directory.' }
    $state = 'missing'
    if ($id) {
        $actual = Invoke-Engine $runtime inspect --format '{{.Config.Image}}' $id
        if (!$LASTEXITCODE -and $actual.Count -eq 1 -and $actual -cmatch $referencePattern) { $result.image = $actual }
        $state = Invoke-Engine $runtime inspect --format '{{.State.Status}}' $id
        if ($LASTEXITCODE -or $state.Count -ne 1) { Stop-Deployment 'Unable to inspect existing container.' }
        switch ($state) {
            'running' { $result.status = 'running' }
            { $_ -in 'exited','stopped','created','configured' } { $result.status = 'stopped' }
            default { $result.status = 'unknown' }
        }
    } else { $result.status = 'missing' }

    $hub = 'docker.io/luzi0390/stellaweft'
    $bundle = !$existing -and (Test-Path image)
    $custom = [bool]$image
    if (!$id -and $mode -ne 'status') {
        if ($result.architecture -eq 'unknown') { Stop-Deployment 'Expected a Linux amd64 or arm64 container engine.' }
        if (!$existing -and !$custom) {
            if (!$version) { $version = $env:STELLAWEFT_TAG }
            if (!$version) {
                if ((Get-Content docker-compose.yml -Raw) -cnotmatch '\$\{STELLAWEFT_TAG:-([^}]+)\}') { Stop-Deployment 'Missing image tag.' }
                $version = $Matches[1]
            }
            $source = $hub
            if ($env:STELLAWEFT_REPOSITORY) { $source = $env:STELLAWEFT_REPOSITORY }
        }
        if ($existing) {
            if ($saved.IMAGE_ID -cnotmatch '^[0-9a-f]{64}$' -or !$saved.REPOSITORY -or !$saved.TAG) {
                Stop-Deployment 'Container missing. Restore the original image and settings manually. No verified image ID recorded.'
            }
            $image = "$($saved.REPOSITORY):$($saved.TAG)"
        } elseif ($bundle) {
            if ((Get-Item -Force image).Attributes -band [IO.FileAttributes]::ReparsePoint) { Stop-Deployment 'Unsafe image directory.' }
            foreach ($file in 'VERSION','SHA256SUMS','image/platform','image/stellaweft.tar') {
                $item = Get-Item -Force -LiteralPath $file -ErrorAction SilentlyContinue
                if (!$item.Length -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) { Stop-Deployment 'Incomplete offline bundle.' }
            }
            $bundleVersion = (Get-Content VERSION -Raw).Trim()
            if ($custom -or $source -cne $hub -or $bundleVersion -cnotmatch $semver -or $version -cne $bundleVersion) {
                Stop-Deployment 'Use the bundled image and version for offline installation.'
            }
            if ((Get-Content image/platform -Raw).Trim() -cne $result.architecture) {
                Stop-Deployment 'Offline bundle does not match the container engine architecture.'
            }
            foreach ($file in 'image/platform','image/stellaweft.tar') {
                $hashes = @(foreach ($line in Get-Content SHA256SUMS) {
                    if ($line -cmatch '^([a-fA-F0-9]{64}) [ *](?:\./)?(.+)$' -and $Matches[2] -ceq $file) { $Matches[1] }
                })
                if ($hashes.Count -ne 1 -or $hashes[0] -ne (Get-FileHash $file -Algorithm SHA256).Hash) {
                    Stop-Deployment 'Offline bundle checksum verification failed.'
                }
            }
            $image = "${hub}:$bundleVersion"
        } elseif (!$custom) {
            $image = "${source}:$version"
        }
        if ($image -cnotmatch $referencePattern) { Stop-Deployment 'Invalid image reference.' }
        $repo = $Matches[1]
        $tag = $Matches[2]
        $digest = $Matches[3]
        $result.image = $image
        if ($mode -eq 'check') {
            if ($bundle) { $result.version = $bundleVersion }
            elseif ($existing -or $offline -or (Test-EngineCommand $runtime image inspect $image)) {
                $localId = Get-LocalImageId
                if ($existing -and $saved.IMAGE_ID -cne $localId) { Stop-Deployment 'Local image differs from the saved image.' }
            } else {
                $result.status = 'unknown'
                Write-DeploymentStatus
                return
            }
            $result.status = 'ready'
        }
    }
    if ($mode -and ($mode -eq 'check' -or $state -ne 'running')) {
        Write-DeploymentStatus
        return
    }

    if (!$id) {
        if ($bundle) {
            Invoke-Engine $runtime load -i image/stellaweft.tar | Out-Null
            if ($LASTEXITCODE) { Stop-Deployment 'Cannot load offline image.' }
        } elseif (!$existing -and !$offline) {
            Invoke-Engine $runtime pull $image | Out-Null
            if ($LASTEXITCODE -and !$custom -and $repo -ceq $hub) {
                $repo = 'ghcr.io/luzi0390/stellaweft'
                $image = "${repo}:$tag"
                Invoke-Engine $runtime pull $image | Out-Null
            }
            if ($LASTEXITCODE) { Stop-Deployment 'Cannot pull the requested image. Check registry access or use --offline.' }
        }
        $localId = Get-LocalImageId
        if ($existing -and $saved.IMAGE_ID -cne $localId) { Stop-Deployment 'Local image differs from saved image. Restore the original image first.' }
        if ($digest) {
            $repo = 'localhost/stellaweft'
            $tag = "sha256-$digest"
            Invoke-Engine $runtime tag $image "${repo}:$tag" | Out-Null
            if ($LASTEXITCODE) { Stop-Deployment 'Cannot tag the local digest image.' }
            $image = "${repo}:$tag"
            if ((Get-LocalImageId) -cne $localId) { Stop-Deployment 'Local digest tag does not match the requested image.' }
        }
        $result.image = $image
        $env:STELLAWEFT_REPOSITORY = $repo
        $env:STELLAWEFT_TAG = $tag
        $pull = @()
        if ($runtime -eq 'docker') { $pull = @('--pull=never') }
        if (!$existing) {
            $actualVersion = Invoke-Engine $runtime run --rm --pull=never --network=none $image version
            if ($LASTEXITCODE -or $actualVersion.Count -ne 1 -or $actualVersion -cnotmatch $semver) { Stop-Deployment 'Unexpected program version.' }
            if ($tag -cmatch $semver -and $actualVersion -cne $tag) { Stop-Deployment 'Image version does not match its requested version.' }
            foreach ($dir in 'data','credentials','backups','logs') {
                if (!(Test-Path $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
            }
            $env:STELLAWEFT_UID = '1000'
            $env:STELLAWEFT_GID = '1000'
            $env:STELLAWEFT_CONFIG = "./$example"
            $bind = Invoke-StellaweftCompose run @pull --rm -T --no-deps -v ./credentials:/app/credentials stellaweft setup-compose @setup
            if ($LASTEXITCODE -or $bind.Count -ne 1 -or $bind -notin '127.0.0.1','0.0.0.0') { Stop-Deployment 'Setup failed. Check project name, public URL, HTTP consent and directory permissions.' }
            if ($bind -eq '0.0.0.0') { Write-Warning 'HTTP on all interfaces exposes credentials and content.' }
            $env:STELLAWEFT_BIND = $bind
            $env:STELLAWEFT_CONFIG = $null
            $settings = @(
                'STELLAWEFT_UID=1000','STELLAWEFT_GID=1000',"STELLAWEFT_BIND=$bind","STELLAWEFT_PORT=$port"
                "STELLAWEFT_REPOSITORY=$repo","STELLAWEFT_TAG=$tag","STELLAWEFT_RUNTIME=$runtime","STELLAWEFT_IMAGE_ID=$localId"
            )
            New-Item -Path .env -ItemType File -Value (($settings -join "`n") + "`n") | Out-Null
            if (!(Test-Path $config)) { Move-Item "data/$config" $config }
        }
        Invoke-StellaweftCompose up -d @pull | Out-Null
        if ($LASTEXITCODE) { Stop-Deployment 'Compose startup failed. Check container and port availability.' }
        $id = Get-ContainerId
        if (!$id) { Stop-Deployment 'Started container not found.' }
    } elseif ($result.status -eq 'stopped') {
        Invoke-StellaweftCompose start stellaweft | Out-Null
        if ($LASTEXITCODE) { Stop-Deployment 'Failed to start the original container.' }
    } elseif ($state -ne 'running') { Stop-Deployment 'Check the existing container state before retrying.' }

    $actualVersion = Invoke-Engine $runtime exec $id stellaweft version
    if (!$LASTEXITCODE -and $actualVersion.Count -eq 1 -and $actualVersion -cmatch $semver) { $result.version = $actualVersion }
    $attempts = 30
    if ($mode) { $attempts = 1 }
    for ($i = 0; $i -lt $attempts; $i++) {
        if ($i) { Start-Sleep -Seconds 1 }
        $response = Invoke-Engine $runtime exec $id wget -q -T 3 -O - http://127.0.0.1:38193/v1/health
        if (!$LASTEXITCODE) { break }
    }
    if ($LASTEXITCODE) {
        $result.status = $result.health = 'unhealthy'
        if (!$mode) { Stop-Deployment 'Health check failed. Check container logs locally before retrying.' }
    } else {
        $result.status = 'running'
        $result.health = 'healthy'
        if ($response -is [string] -and $response -cmatch '"web"\s*:\s*"(disabled|ready|assets_unavailable|version_mismatch|invalid_config)"') {
            $result.web = $Matches[1]
        }
    }
    Write-DeploymentStatus
    if (!$existing) {
        Write-Host "Local Owner Agent: bind http://127.0.0.1:$port/mcp using credentials/owner.token locally. Verify owner with get_workspace_info. Never paste tokens into chat."
        Write-Host "Remote Owner Agent: verify $publicUrl and request a private, one-time Owner device code on the server."
        Write-Host 'https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#owner-device'
    }
} catch {
    $result.status = 'error'
    if (!$result.detail) { $result.detail = 'Deployment failed. Check Compose, local files and permissions.' }
    if ($json) { Write-DeploymentStatus }
    else { [Console]::Error.WriteLine($result.detail) }
    exit 1
} finally {
    foreach ($key in $original.Keys) { [Environment]::SetEnvironmentVariable($key, $original[$key]) }
    Pop-Location
}
