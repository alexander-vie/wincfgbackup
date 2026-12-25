#requires -Version 5.1
<#
.SYNOPSIS
    Prueft, testet und baut cfgbackup.

.DESCRIPTION
    Drei Schritte, in dieser Reihenfolge: vet, test, build. Bricht beim ersten
    Fehler ab.

    Das Ergebnis landet standardmaessig NICHT im Repo, sondern unter
    %LOCALAPPDATA%\cfgbackup\bin. Grund: Ist der Arbeitsordner durch Controlled
    Folder Access geschuetzt, darf ein unsigniertes, selbst gebautes Binary dort
    nicht schreiben.

.PARAMETER Out
    Zielpfad der Exe. Standard: %LOCALAPPDATA%\cfgbackup\bin\cfgbackup.exe

.PARAMETER SkipTests
    Nur bauen, nicht testen (fuer schnelle Zwischenlaeufe).
#>
[CmdletBinding()]
param(
    [string]$Out,
    [switch]$SkipTests
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot

function Find-Go {
    $candidate = Get-Command go.exe -ErrorAction SilentlyContinue
    if ($candidate) { return $candidate.Source }

    # MSI-Installer (winget) landet in Program Files, Scoop/Manuell in LOCALAPPDATA.
    $candidates = @(
        (Join-Path ${env:ProgramFiles} 'Go\bin\go.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Go\bin\go.exe'),
        (Join-Path $env:USERPROFILE 'go\bin\go.exe')
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path $candidate)) { return $candidate }
    }

    throw "go.exe nicht gefunden. Go >= 1.24 installieren: winget install GoLang.Go"
}

$go = Find-Go
Write-Host "go: $(& $go version)" -ForegroundColor Cyan

if (-not $Out) {
    $Out = Join-Path $env:LOCALAPPDATA 'cfgbackup\bin\cfgbackup.exe'
}

Push-Location $repo
try {
    Write-Host '== go vet' -ForegroundColor Cyan
    & $go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "go vet fehlgeschlagen" }

    if (-not $SkipTests) {
        Write-Host '== go test' -ForegroundColor Cyan
        & $go test ./...
        if ($LASTEXITCODE -ne 0) { throw "go test fehlgeschlagen" }
    }

    Write-Host '== go build' -ForegroundColor Cyan
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Out) | Out-Null
    & $go build -trimpath -ldflags '-s -w' -o $Out ./cmd/cfgbackup
    if ($LASTEXITCODE -ne 0) { throw "go build fehlgeschlagen" }
}
finally {
    Pop-Location
}

$size = '{0:N1} MB' -f ((Get-Item $Out).Length / 1MB)
Write-Host "fertig: $Out ($size)" -ForegroundColor Green
