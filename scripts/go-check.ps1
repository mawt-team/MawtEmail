$ErrorActionPreference = "Continue"
Set-Location "e:\software\EmailServer"
$go = "C:\Program Files\Go\bin\go.exe"

Write-Host "==> go build ./..."
& $go build ./...
Write-Host ("build exit: " + $LASTEXITCODE)
if ($LASTEXITCODE -ne 0) { exit 1 }

Write-Host "==> go vet ./..."
& $go vet ./...
Write-Host ("vet exit: " + $LASTEXITCODE)
if ($LASTEXITCODE -ne 0) { exit 1 }

Write-Host "==> go test ./..."
& $go test ./...
Write-Host ("test exit: " + $LASTEXITCODE)
