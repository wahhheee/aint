#requires -Version 7.2
# 仅供本机 Windows 使用。密码由当前用户的 DPAPI 保护，正式发布流水线直接调用 sign-android.mjs。
[CmdletBinding(DefaultParameterSetName = 'Sign')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Create')] [switch] $CreateKey,
    [Parameter(Mandatory, ParameterSetName = 'Backup')] [string] $Backup
)
$ErrorActionPreference = 'Stop'
if (-not $IsWindows) { throw '本机密钥需要 Windows 用户配置文件' }
$root = Split-Path -Parent $PSScriptRoot
$folder = Join-Path $root '.exclude/native/signing'
$store = Join-Path $folder 'aint.p12'
$passwordFile = Join-Path $folder 'password.dpapi'
$jdk = $env:JAVA_HOME ?? 'C:/Program Files/Android/Android Studio/jbr'
$tool = Join-Path $jdk 'bin/keytool.exe'
if (-not (Test-Path -LiteralPath $tool -PathType Leaf)) { $tool = (Get-Command keytool.exe).Source }

$previousStore = $env:AINT_KEYSTORE
$previousPassword = $env:AINT_STORE_PASS
$previousAlias = $env:AINT_KEY_ALIAS
$previousKeyPassword = $env:AINT_KEY_PASS
try {
    $env:AINT_KEYSTORE = $store
    $env:AINT_KEY_ALIAS = 'aint'
    $env:AINT_KEY_PASS = $null
    if ($CreateKey) {
        if (Test-Path -LiteralPath $folder) { throw '签名目录已存在。为防止覆盖原有密钥，本次未创建任何文件。' }
        $dir = New-Item -ItemType Directory -Path $folder -Force
        $acl = Get-Acl -LiteralPath $dir.FullName
        $acl.SetAccessRuleProtection($true, $false)
        $acl.AddAccessRule([System.Security.AccessControl.FileSystemAccessRule]::new(
            [System.Security.Principal.WindowsIdentity]::GetCurrent().User,
            'FullControl', 'ContainerInherit, ObjectInherit', 'None', 'Allow'))
        Set-Acl -LiteralPath $dir.FullName -AclObject $acl
        $env:AINT_STORE_PASS = [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
        ConvertTo-SecureString $env:AINT_STORE_PASS -AsPlainText -Force | ConvertFrom-SecureString |
            Set-Content -LiteralPath $passwordFile -Encoding ascii
        & $tool -genkeypair -keystore $store -storetype PKCS12 -storepass:env AINT_STORE_PASS -keyalg RSA -keysize 4096 -validity 15000 -alias aint -dname 'CN=AINT Local Release'
        if ($LASTEXITCODE) { throw '创建签名密钥失败' }
        Write-Host "已创建密钥 $store。请使用 -Backup 指定一个安全的离线备份位置。"
        return
    }
    if (-not (Test-Path -LiteralPath $store -PathType Leaf)) { throw '未找到已有密钥。首次发布才应使用 -CreateKey 创建新密钥。' }
    $password = Get-Content -LiteralPath $passwordFile | ConvertTo-SecureString
    $env:AINT_STORE_PASS = ConvertFrom-SecureString $password -AsPlainText
    if ($Backup) {
        if (Test-Path -LiteralPath $Backup) { throw '请指定一个新文件作为备份目标' }
        # keytool 在控制台单独询问备份密码，备份可在其他设备上直接使用。
        & $tool -importkeystore -srckeystore $store -srcstoretype PKCS12 -srcstorepass:env AINT_STORE_PASS -destkeystore $Backup -deststoretype PKCS12
        if ($LASTEXITCODE) { throw '备份失败' }
        return
    }
    Push-Location $root
    try {
        node scripts/sign-android.mjs
        if ($LASTEXITCODE) { throw 'APK 签名失败' }
    } finally { Pop-Location }
} finally {
    $env:AINT_KEYSTORE = $previousStore
    $env:AINT_STORE_PASS = $previousPassword
    $env:AINT_KEY_ALIAS = $previousAlias
    $env:AINT_KEY_PASS = $previousKeyPassword
}
