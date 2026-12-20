# Agent build step. Run in a fresh, noninteractive PowerShell process.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
foreach ($name in 'KALCP_SETUP_KEY_ID','KALSHI_API_KEY_ID','KALSHI_PRIVATE_KEY_PATH','KALSHI_PRIVATE_KEY_PEM','GOOS','GOARCH','GOROOT','GOFLAGS') {
    [Environment]::SetEnvironmentVariable($name, $null, 'Process')
}
$env:CGO_ENABLED = '0'
$env:GOWORK = 'off'
$env:GOENV = 'off'
$env:GOTOOLCHAIN = 'local'
$work = Join-Path ([IO.Path]::GetTempPath()) ('kalcp-build-' + [Guid]::NewGuid().ToString('N'))
$tools = Join-Path $work 'tools'
$null = New-Item -ItemType Directory -Path $tools -Force
$success = $false
try {
    $go = Get-Command go.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($go -and ((& $go.Source version) -match '^go version go(1\.(2[5-9]|[3-9][0-9]|[1-9][0-9]{2,})|[2-9][0-9]*\.)')) {
        $compiler = $go.Source
    } else {
        $arch = $env:PROCESSOR_ARCHITECTURE
        if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
        switch ($arch) {
            'ARM64' { $digest = 'c197d382c02a4f74f1d693fd055d8901d485457f8509c3ddd07a445635d86ef3' }
            'AMD64' { $digest = '9c7ccefaccc9865cc5493fb02f6eddc053d45acbc6e86f30ab6c400613d7fcf4' }
            default { throw 'This host needs an available Go 1.25+ compiler.' }
        }
        $archive = Join-Path $work 'go.zip'
        $url = "https://go.dev/dl/go1.26.12.windows-$($arch.ToLowerInvariant()).zip"
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive
        if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $digest) {
            throw 'Go download verification failed.'
        }
        Expand-Archive -LiteralPath $archive -DestinationPath $work
        $compiler = Join-Path $work 'go\bin\go.exe'
    }
    & $compiler build -buildvcs=false -mod=readonly -trimpath -o $tools . ./cmd/setup
    if ($LASTEXITCODE -ne 0) { throw 'Could not build Kalcp. Check dependency access and retry.' }
    $success = $true
    Write-Output (Join-Path $tools 'setup.exe')
} finally {
    if ($success) {
        foreach ($name in 'go','go.zip') {
            $item = Join-Path $work $name
            if (Test-Path -LiteralPath $item) { Remove-Item -Recurse -Force -LiteralPath $item }
        }
    } else {
        Remove-Item -Recurse -Force -LiteralPath $work
    }
}
