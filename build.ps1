# Builds bin\PicMend.exe. Needs Go 1.26 or newer and Node 22 or newer.
# The release workflow sets the parameters. Without UpdateUrl and UpdateKey the program does not look for updates.
param(
    [string] $Version = '0.0.0-dev',
    [string] $UpdateUrl = '',
    [string] $UpdateKey = '',
    [string] $Output = 'bin\PicMend.exe'
)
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
    Step 'Test frontend' { npm test }
    Step 'Build frontend' { npm run build }
}
finally { Pop-Location }

Step 'Load Go packages' { go mod tidy }
Step 'Check Go' { go vet ./... }
Step 'Test' { go test ./internal/... }

# Go adds the Git commit by itself.
$date = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')
$flags = "-s -w -H windowsgui -X main.version=$Version -X main.buildDate=$date -X main.updateURL=$UpdateUrl -X main.updateKey=$UpdateKey"
Step "Build $Output" { go build -tags production -trimpath -buildvcs=true -ldflags $flags -o $Output . }
Write-Host "Done: $Output, version $Version" -ForegroundColor Green
