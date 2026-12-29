# Builds bin\PicMend.exe. Needs Go 1.26 or newer and Node 22 or newer.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

function Step([string] $Name, [scriptblock] $Command) {
    Write-Host "== $Name" -ForegroundColor Cyan
    & $Command
    if ($LASTEXITCODE -ne 0) { throw "$Name failed." }
}

Push-Location frontend
try {
    Step 'Install frontend packages' { npm ci }
    Step 'Check frontend' { npm run check }
    Step 'Build frontend' { npm run build }
}
finally { Pop-Location }

Step 'Load Go packages' { go mod tidy }
Step 'Test' { go test ./internal/... }
Step 'Build PicMend.exe' { go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o bin\PicMend.exe . }
Write-Host 'Done: bin\PicMend.exe' -ForegroundColor Green
