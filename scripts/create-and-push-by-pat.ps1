Param(
    [string]$RepoName = 'vpn',
    [string]$Owner = 'launionvida',
    [ValidateSet('public','private')][string]$Visibility = 'public'
)

Write-Host "This script will create https://github.com/$Owner/$RepoName and push the current repo."
Write-Host "It will ask for a Personal Access Token (PAT) with 'repo' scope."

# Source the token: prefer env var, then file `tocken` in repo root, then prompt interactively
if ($env:GITHUB_TOKEN) {
    $token = $env:GITHUB_TOKEN
    Write-Host "Using token from GITHUB_TOKEN env var"
    $tokenFromFile = $false
} elseif (Test-Path .\tocken) {
    try {
        $token = Get-Content .\tocken -Raw
        $token = $token.Trim()
        Write-Host "Using token from file .\tocken (will be deleted after push)"
        $tokenFromFile = $true
    } catch {
        Write-Error "Failed reading .\tocken: $($_.Exception.Message)"; exit 1
    }
} else {
    $secure = Read-Host -Prompt 'Personal Access Token (input hidden)' -AsSecureString
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    $token = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)
    $tokenFromFile = $false
}

$body = @{ name = $RepoName; private = ($Visibility -eq 'private') } | ConvertTo-Json

Write-Host "Creating repository via GitHub API..."
try {
    $resp = Invoke-RestMethod -Uri 'https://api.github.com/user/repos' -Method Post -Headers @{ Authorization = "token $token"; 'User-Agent' = 'vpn-publish-script' } -Body $body -ContentType 'application/json'
    Write-Host "Repository created: $($resp.html_url)"
} catch {
    Write-Error "Failed to create repo: $($_.Exception.Message)"
    exit 1
}

$repoUrl = "https://github.com/$Owner/$RepoName.git"
$escaped = $token.replace('#','%23')
$tempUrl = "https://$escaped@github.com/$Owner/$RepoName.git"

Write-Host "Adding remote 'origin' with temporary token and pushing..."
git remote remove origin 2>$null | Out-Null
git remote add origin $tempUrl
git push -u origin HEAD
if ($LASTEXITCODE -ne 0) { Write-Error "Push failed"; exit 1 }
git push --tags
git remote set-url origin $repoUrl
Write-Host "Push complete and remote reset to $repoUrl"

# If we read the token from a file, remove it now for security
if ($tokenFromFile) {
    try {
        Remove-Item .\tocken -Force -ErrorAction SilentlyContinue
        Write-Host "Removed .\tocken file"
    } catch {
        Write-Warning "Could not remove .\tocken: $($_.Exception.Message)"
    }
}
