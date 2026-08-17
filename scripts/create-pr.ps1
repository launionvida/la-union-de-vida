param(
    [string]$Base = 'main',
    [string]$Head = '' , # if empty, uses current branch
    [string]$Title = 'Merge feature/wireguard-prototype into main',
    [string]$Body = 'This PR merges the WireGuard prototype into main.'
)

function Get-RemoteOriginUrl {
    $url = git config --get remote.origin.url 2>$null
    return $url.Trim()
}

function Parse-OwnerRepo($url) {
    if ($url -match 'github.com[:/](.+?)/(.+?)(?:\.git)?$') {
        return @{ owner = $matches[1]; repo = $matches[2] }
    }
    return $null
}

$remote = Get-RemoteOriginUrl
if (-not $remote) { Write-Error 'No remote origin found'; exit 1 }
$or = Parse-OwnerRepo $remote
if (-not $or) { Write-Error "Cannot parse owner/repo from '$remote'"; exit 1 }

if (-not $Head) {
    $Head = git rev-parse --abbrev-ref HEAD
}

# get token: GITHUB_TOKEN env, then file 'tocken', then prompt
if ($env:GITHUB_TOKEN) {
    $token = $env:GITHUB_TOKEN
} elseif (Test-Path .\tocken) {
    $token = (Get-Content .\tocken -Raw).Trim()
} else {
    $secure = Read-Host -Prompt 'Personal Access Token (input hidden)' -AsSecureString
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    $token = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)
}

if (-not $token) { Write-Error 'No token provided'; exit 1 }

$apiUrl = "https://api.github.com/repos/$($or.owner)/$($or.repo)/pulls"
$body = @{ title = $Title; head = $Head; base = $Base; body = $Body } | ConvertTo-Json

try {
    $resp = Invoke-RestMethod -Uri $apiUrl -Method Post -Headers @{ Authorization = "token $token"; 'User-Agent' = 'vpn-create-pr' } -Body $body -ContentType 'application/json'
    Write-Host "PR created: $($resp.html_url)"
} catch {
    Write-Error "Failed to create PR: $($_.Exception.Message)"
    if ($_.Exception.Response -ne $null) {
        $r = $_.Exception.Response.GetResponseStream(); $sr = New-Object System.IO.StreamReader($r); $txt = $sr.ReadToEnd(); Write-Host $txt
    }
    exit 1
}

# if token read from file, remove it
if (Test-Path .\tocken) {
    try { Remove-Item .\tocken -Force -ErrorAction SilentlyContinue; Write-Host 'Removed .\tocken' } catch {}
}
