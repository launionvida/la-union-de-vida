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
    $OutputDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) '..\demo\mesh'
}
$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)

if ($Clean) {
    if (Test-Path $OutputDir) {
        Remove-Item -Path $OutputDir -Recurse -Force
    }
}
New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null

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
    try { return @(Invoke-VpnApi -Method 'GET' -Path '/api/users') }
    catch { return @() }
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

function Get-VpnNodes {
    try { return @(Invoke-VpnApi -Method 'GET' -Path '/api/nodes') }
    catch { return @() }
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

    Invoke-VpnApi -Method 'POST' -Path '/api/nodes/register' -Body $payload | Out-Null
}

function Save-NodeConfig {
    param(
        [string]$NodeID,
        [string]$TargetPath
    )

    $config = Invoke-VpnApi -Method 'GET' -Path "/api/nodes/$NodeID/wg"
    Set-Content -Path $TargetPath -Value $config -Encoding UTF8
    return $TargetPath
}

try {
    $null = Invoke-VpnApi -Method 'GET' -Path '/api/users' | Out-Null
}
catch {
    throw "VPN controller not reachable at $BaseUri. Start vpnserver.exe first."
}

$users = @('ops', 'eng', 'dev')
foreach ($user in $users) {
    Ensure-VpnUser -Name $user
}

$nodePlan = @(
    @{ User = 'ops'; NodeID = 'node-alpha'; PublicKey = 'pub-alpha-mesh'; Name = 'office-laptop'; MachineType = 'linux'; AllowedIPs = @('10.0.0.2/32') },
    @{ User = 'eng'; NodeID = 'node-beta'; PublicKey = 'pub-beta-mesh'; Name = 'build-box'; MachineType = 'linux'; AllowedIPs = @('10.0.0.3/32') },
    @{ User = 'dev'; NodeID = 'node-gamma'; PublicKey = 'pub-gamma-mesh'; Name = 'dev-laptop'; MachineType = 'linux'; AllowedIPs = @('10.0.0.4/32') }
)

$createdFiles = @()
foreach ($item in $nodePlan) {
    $authKey = Ensure-VpnKey -User $item.User
    Ensure-VpnNode -AuthKey $authKey -NodeID $item.NodeID -PublicKey $item.PublicKey -Name $item.Name -MachineType $item.MachineType -AllowedIPs $item.AllowedIPs
    $target = Join-Path $OutputDir "$($item.NodeID).conf"
    $createdFiles += Save-NodeConfig -NodeID $item.NodeID -TargetPath $target
}

Write-Host "Mesh demo generated for $($createdFiles.Count) nodes."
foreach ($file in $createdFiles) {
    Write-Host "  $file"
}
