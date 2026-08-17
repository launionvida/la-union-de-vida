[CmdletBinding()]
param(
    [string]$BaseUri = 'http://127.0.0.1:8080',
    [string]$OutputDir,
    [switch]$Clean
)

$ProgressPreference = 'SilentlyContinue'
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ([string]::IsNullOrWhiteSpace($OutputDir)) {
    $OutputDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) '..\demo'
}
$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
if ($Clean) {
    Get-ChildItem -Path $OutputDir -File -Force | Remove-Item -Force -ErrorAction SilentlyContinue
}

function Invoke-VpnApi {
    param(
        [ValidateSet('GET', 'POST')]
        [string]$Method,
        [string]$Path,
        [string]$Body = $null
    )

    $uri = "$BaseUri$Path"
    if ($Body) {
        return Invoke-RestMethod -Method $Method -Uri $uri -ContentType 'application/json' -Body $Body
    }
    return Invoke-RestMethod -Method $Method -Uri $uri
}

function Get-VpnUsers {
    try {
        return @(Invoke-VpnApi -Method 'GET' -Path '/api/users')
    }
    catch {
        return @()
    }
}

function Ensure-VpnUser {
    param([string]$Name)

    $users = Get-VpnUsers
    foreach ($user in $users) {
        if ($user.name -eq $Name) { return }
    }

    Invoke-VpnApi -Method 'POST' -Path '/api/users' -Body (@{ name = $Name } | ConvertTo-Json -Compress) | Out-Null
}

function Ensure-VpnKey {
    param([string]$User)

    $response = Invoke-VpnApi -Method 'POST' -Path '/api/authkeys' -Body (@{ user = $User } | ConvertTo-Json -Compress)
    return $response.key
}

function Ensure-VpnToken {
    param([string]$User)

    $response = Invoke-VpnApi -Method 'POST' -Path '/api/tokens' -Body (@{ user = $User } | ConvertTo-Json -Compress)
    return $response.token
}

function Get-VpnNodes {
    try {
        return @(Invoke-VpnApi -Method 'GET' -Path '/api/nodes')
    }
    catch {
        return @()
    }
}

function Ensure-VpnNode {
    param(
        [string]$AuthKey,
        [string]$NodeID,
        [string]$PublicKey,
        [string]$Name,
        [string]$MachineType,
        [string[]]$AllowedIPs
    )

    $nodes = Get-VpnNodes
    foreach ($node in $nodes) {
        if ($node.node_id -eq $NodeID) { return }
    }

    $payload = @{
        auth_key = $AuthKey
        node_id = $NodeID
        public_key = $PublicKey
        name = $Name
        machine_type = $MachineType
        allowed_ips = $AllowedIPs
    } | ConvertTo-Json -Compress

    try {
        $uri = "$BaseUri/api/nodes/register"
        Invoke-RestMethod -Method 'POST' -Uri $uri -ContentType 'application/json' -Body $payload -ErrorAction Stop | Out-Null
    }
    catch {
        $errMsg = $_.Exception.Message
        if ($errMsg -like '*already registered*' -or $errMsg -like '*already exists*') {
            Write-Host "Node $NodeID already registered, skipping."
            return
        }
        throw
    }
}

function Save-NodeConfig {
    param(
        [string]$NodeID,
        [string]$OutputPath
    )

    $config = Invoke-VpnApi -Method 'GET' -Path "/api/nodes/$NodeID/wg"
    Set-Content -Path $OutputPath -Value $config -Encoding UTF8
    return $OutputPath
}

try {
    $null = Invoke-VpnApi -Method 'GET' -Path '/api/users' | Out-Null
}
catch {
    throw "VPN controller not reachable at $BaseUri. Start vpnserver.exe first."
}

$users = @('ops-demo', 'eng-demo')
foreach ($user in $users) {
    Ensure-VpnUser -Name $user
}

$nodePlan = @(
    @{ User = 'ops-demo'; NodeID = 'node-alpha-demo'; PublicKey = 'pub-alpha-demo'; Name = 'office-laptop'; MachineType = 'linux'; AllowedIPs = @('10.0.0.2/32') },
    @{ User = 'eng-demo'; NodeID = 'node-beta-demo'; PublicKey = 'pub-beta-demo'; Name = 'build-box'; MachineType = 'linux'; AllowedIPs = @('10.0.0.3/32') },
    @{ User = 'eng-demo'; NodeID = 'node-gamma-demo'; PublicKey = 'pub-gamma-demo'; Name = 'dev-laptop'; MachineType = 'linux'; AllowedIPs = @('10.0.0.4/32') }
)

$createdFiles = @()

# Create a token per user for authorized actions
$userTokens = @{}
foreach ($u in $users) {
    $userTokens[$u] = Ensure-VpnToken -User $u
}
foreach ($item in $nodePlan) {
    $authKey = Ensure-VpnKey -User $item.User
    try {
        Ensure-VpnNode -AuthKey $authKey -NodeID $item.NodeID -PublicKey $item.PublicKey -Name $item.Name -MachineType $item.MachineType -AllowedIPs $item.AllowedIPs
    }
    catch {
        Write-Host "Warning: failed to register node $($item.NodeID): $($_.Exception.Message)"
    }

    $target = Join-Path $OutputDir "$($item.NodeID).conf"
    try {
        $token = $userTokens[$item.User]
        $uri = "$BaseUri/api/nodes/$($item.NodeID)/wg"
        $headers = @{ Authorization = "Bearer $token" }
        $config = Invoke-RestMethod -Method 'GET' -Uri $uri -Headers $headers -ErrorAction Stop
        Set-Content -Path $target -Value $config -Encoding UTF8
        $createdFiles += $target
    }
    catch {
        Write-Host "Warning: failed to save config for $($item.NodeID): $($_.Exception.Message)"
    }
}

Write-Host 'Generated demo files:'
foreach ($file in $createdFiles) {
    Write-Host "  $file"
}

Write-Host "Total files: $($createdFiles.Count)"
