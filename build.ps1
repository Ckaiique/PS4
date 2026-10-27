# Roda os testes e gera os executaveis em bin\.
#   .\build.ps1          testes + build
#   .\build.ps1 -SemTeste so o build
param([switch]$SemTeste)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

if (-not $SemTeste) {
    go vet ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    go test ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
}

go build -o bin/kst-tools.exe ./cmd/kst-tools
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go build -o bin/installer-smoke.exe ./cmd/installer-smoke
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Write-Host "ok: bin\kst-tools.exe e bin\installer-smoke.exe"
