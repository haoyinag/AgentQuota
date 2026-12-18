param(
    [Parameter(Mandatory = $true, Position = 0)]
    [ValidatePattern('^v\d+\.\d+\.\d+(-[\w\.]+)?$')]
    [string]$Version,

    [Parameter(Position = 1)]
    [string]$Message = "",

    [switch]$DryRun
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($Message)) {
    $Message = "release: $Version"
}

$goBin = "go"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $portable = "$env:LOCALAPPDATA\Programs\Go\bin\go.exe"
    if (Test-Path $portable) {
        $goBin = $portable
    } else {
        throw "Go toolchain not found in PATH or $portable"
    }
}

$branch = (git rev-parse --abbrev-ref HEAD).Trim()
if (-not $branch -or $branch -eq "HEAD") {
    throw "Detached HEAD is not supported for release."
}

Write-Host "==> [1/5] Checking duplicate release guards..." -ForegroundColor Cyan
$localTag = ("$(git tag -l $Version)").Trim()
if ($localTag -eq $Version) {
    throw "Release aborted: local tag '$Version' already exists. Bump to a new version."
}

$remoteTag = (git ls-remote --tags origin "refs/tags/$Version" 2>$null)
if ($remoteTag) {
    throw "Release aborted: remote tag '$Version' already exists on origin. Bump to a new version."
}

$status = git status --porcelain
$headTag = (git describe --exact-match --tags HEAD 2>$null)
if (-not $status -and $headTag) {
    throw "Release aborted: working tree is clean and HEAD is already tagged as '$headTag'. Nothing new to release."
}

Write-Host "==> [2/5] Running go vet & go test..." -ForegroundColor Cyan
& $goBin vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $goBin test -count=1 ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> [3/5] Checking git status on branch '$branch'..." -ForegroundColor Cyan
if ($DryRun) {
    Write-Host "[DryRun] Branch:  $branch" -ForegroundColor Yellow
    Write-Host "[DryRun] Version: $Version" -ForegroundColor Yellow
    Write-Host "[DryRun] Message: $Message" -ForegroundColor Yellow
    if ($status) {
        Write-Host "[DryRun] Would commit pending changes and create tag $Version" -ForegroundColor Yellow
    } else {
        Write-Host "[DryRun] Working tree clean; would create tag $Version on new commits" -ForegroundColor Yellow
    }
    Write-Host "[DryRun] Would run: git push origin $branch --tags" -ForegroundColor Yellow
    exit 0
}

if ($status) {
    Write-Host "==> [4/5] Committing changes..." -ForegroundColor Cyan
    git add -A
    git commit -m $Message
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} else {
    Write-Host "==> [4/5] Working tree clean, skipping commit." -ForegroundColor Cyan
}

Write-Host "==> [5/5] Tagging $Version and pushing to origin/$branch..." -ForegroundColor Cyan
git tag $Version
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
git push origin $branch --tags
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "Released $Version successfully! Check GitHub Actions for build artifacts." -ForegroundColor Green
