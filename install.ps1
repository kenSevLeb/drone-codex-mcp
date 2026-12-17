$ErrorActionPreference = 'Stop'
$cpu = $env:PROCESSOR_ARCHITEW6432
if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "Unsupported Windows architecture: $cpu" }
}
$name = "drone-mcp-windows-$arch"
$archive = Join-Path $PSScriptRoot "dist\$name.zip"
$temp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
try {
    New-Item -ItemType Directory -Path $temp | Out-Null
    if (!(Test-Path -LiteralPath $archive)) {
        $version = (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'VERSION') -Raw).Trim()
        $base = "https://github.com/kenSevLeb/drone-codex-mcp/releases/download/$version"
        $archive = Join-Path $temp "$name.zip"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$name.zip" -OutFile $archive
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$name.zip.sha256" -OutFile "$archive.sha256"
    }
    $expected = ((Get-Content -LiteralPath "$archive.sha256" -Raw).Trim() -split '\s+')[0]
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) {
        throw 'Drone MCP archive checksum mismatch'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $temp
    & (Join-Path $temp "$name\drone-mcp.exe") install
    if ($LASTEXITCODE -ne 0) { throw "Drone MCP installation failed ($LASTEXITCODE)" }
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force -Recurse }
}
