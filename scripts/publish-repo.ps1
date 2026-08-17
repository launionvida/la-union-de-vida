param(
    [ValidateSet('auto','gh','pat','ssh')]
    [string]$Method = 'auto',
    [string]$RepoName = '', # owner/repo when creating with gh
    [string]$RepoUrl = '',  # full URL when using PAT or SSH
    [ValidateSet('public','private')]
    [string]$Visibility = 'public',
    [switch]$DryRun
)

function Write-Run([string]$cmd) {
    if ($DryRun) { Write-Host "DRYRUN: $cmd" } else { Write-Host $cmd; iex $cmd }
}

function GhAvailable() {
    $gh = Get-Command gh -ErrorAction SilentlyContinue
    return $null -ne $gh
}

function GhAuthenticated() {
    try {
        $out = gh auth status 2>&1
        return $LASTEXITCODE -eq 0
    } catch {
        return $false
    }
}

if ($Method -eq 'auto') {
    if (GhAvailable -and GhAuthenticated) { $Method = 'gh' } else { $Method = 'pat' }
}

switch ($Method) {
    'gh' {
        if (-not (GhAvailable)) { Write-Error "gh not found. Install GitHub CLI or use -Method pat."; exit 1 }
        if (-not $RepoName) { Write-Error "Provide -RepoName owner/repo for gh mode."; exit 1 }
        $vis = if ($Visibility -eq 'public') { '--public' } else { '--private' }
        $cmd = "gh repo create $RepoName $vis --source=. --push"
        Write-Host "Using gh to create and push the repo..."
        Write-Run $cmd
        exit $LASTEXITCODE
    }
    'pat' {
        if (-not $RepoUrl) { Write-Error "Provide -RepoUrl like https://github.com/owner/repo.git for pat mode."; exit 1 }
        Write-Host "PAT mode: se solicitará el token de forma segura en la terminal. No lo envíes por chat."
        $secure = Read-Host -Prompt 'Personal Access Token (input hidden)' -AsSecureString
        $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
        $token = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr)
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr)

        # Build a temporary remote URL embedding the token (not saved)
        $escaped = $token.replace('#','%23')
        if ($RepoUrl -match '^https://') {
            # strip https:// prefix
            $suffix = $RepoUrl.Substring(8)
            $tempUrl = "https://$escaped@$suffix"
        } else {
            Write-Error "RepoUrl must begin with https:// when using PAT mode."; exit 1
        }

        Write-Host "Adding remote 'origin' (temporary with token) and pushing..."
        if ($DryRun) {
            Write-Host "DRYRUN: git remote add origin $tempUrl"
            Write-Host "DRYRUN: git push -u origin HEAD"
            Write-Host "DRYRUN: git push --tags"
            Write-Host "DRYRUN: git remote set-url origin $RepoUrl"
            exit 0
        }

        git remote remove origin 2>$null | Out-Null
        git remote add origin $tempUrl
        if ($LASTEXITCODE -ne 0) { Write-Error "Failed to add remote with token"; exit 1 }
        git push -u origin HEAD
        if ($LASTEXITCODE -ne 0) { Write-Error "Push failed"; exit 1 }
        git push --tags
        # reset remote to safe URL without token
        git remote set-url origin $RepoUrl
        Write-Host "Pushed and reset remote URL. No token stored.";
        exit 0
    }
    'ssh' {
        if (-not $RepoUrl) { Write-Error "Provide -RepoUrl like git@github.com:owner/repo.git for ssh mode."; exit 1 }
        Write-Host "Using SSH remote URL..."
        if ($DryRun) { Write-Host "DRYRUN: git remote add origin $RepoUrl"; Write-Host "DRYRUN: git push -u origin HEAD"; Write-Host "DRYRUN: git push --tags"; exit 0 }
        git remote remove origin 2>$null | Out-Null
        git remote add origin $RepoUrl
        git push -u origin HEAD
        git push --tags
        exit $LASTEXITCODE
    }
    default {
        Write-Error "Unknown method: $Method"
        exit 1
    }
}
