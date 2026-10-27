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

go build -o bin/ps4fileserver.exe ./cmd/ps4fileserver
if ($LASTEXITCODE) { exit $LASTEXITCODE }
go build -o bin/installer-smoke.exe ./cmd/installer-smoke
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Write-Host "ok: bin\ps4fileserver.exe e bin\installer-smoke.exe"
