param(
    [ValidatePattern('^[a-fA-F0-9]{40}$')][string]$Thumbprint,
    [ValidatePattern('^https?://[^\s]+$')][string]$TimestampServer,
    [switch]$Acceptance
)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
if ($Thumbprint -or $TimestampServer) {
    if (!$Thumbprint -or !$TimestampServer) { throw '签名构建须同时指定代码签名证书指纹和时间戳服务。' }
    $cert = Get-ChildItem Cert:\CurrentUser\My,Cert:\LocalMachine\My -CodeSigningCert |
        Where-Object { $_.Thumbprint -eq $Thumbprint -and $_.HasPrivateKey -and $_.NotBefore -le (Get-Date) -and $_.NotAfter -gt (Get-Date) } |
        Select-Object -First 1
    if (!$cert) { throw '未找到指定的有效代码签名证书及私钥，已停止构建。' }
}
pnpm exec tsc --noEmit
if ($LASTEXITCODE) { throw '前端类型检查失败' }
pnpm build
if ($LASTEXITCODE) { throw '前端构建失败' }
New-Item -ItemType Directory -Path build/bin -Force | Out-Null
go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o build/bin/心笔AI.exe .
if ($LASTEXITCODE) { throw '桌面构建失败' }
$files = @('build/bin/心笔AI.exe','build/bin/安装.ps1','build/bin/准备向量模型.ps1','build/bin/启动本地写作.ps1')
Copy-Item -LiteralPath 安装.ps1,准备向量模型.ps1,启动本地写作.ps1 -Destination build/bin -Force
if ($Thumbprint) {
    foreach ($file in $files) {
        Set-AuthenticodeSignature -LiteralPath $file -Certificate $cert -HashAlgorithm SHA256 -TimestampServer $TimestampServer | Out-Null
        $sig = Get-AuthenticodeSignature -LiteralPath $file
        if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.Thumbprint -ne $Thumbprint -or !$sig.TimeStamperCertificate) {
            throw "签名或时间戳验证失败，停止打包 $file"
        }
    }
} else { Write-Warning '正在生成未签名的测试包。' }
(Get-FileHash -LiteralPath build/bin/心笔AI.exe).Hash | Set-Content build/bin/程序校验值.txt -Encoding ASCII
$licenses = 'build/bin/第三方许可.txt'
$modules = go list -deps -tags desktop,production -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Dir}}{{end}}{{end}}' .
if ($LASTEXITCODE) { throw '无法枚举 Go 模块' }
$items = @("Go|$(go env GOROOT)") + @($modules | Where-Object { $_ } | Sort-Object -Unique)
foreach ($name in 'react','react-dom','lucide-react') { $items += "$name|node_modules/$name" }
$scheduler = node -p "require.resolve('scheduler', {paths:[require.resolve('react-dom')]})" | Split-Path
$items += "scheduler|$scheduler"
$notices = foreach ($item in $items) {
    $name,$dir = $item.Split('|')
    $licenseFiles = Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICENSE|NOTICE|COPYING)(\..*)?$' }
    if (!$licenseFiles) { throw "无法找到许可文件 $name" }
    "【$name】"
    foreach ($file in $licenseFiles) { Get-Content -LiteralPath $file.FullName -Encoding UTF8 -Raw }
}
$notices | Set-Content $licenses -Encoding UTF8
$files += 'build/bin/程序校验值.txt',$licenses
$package = if ($Thumbprint) { 'build/心笔AI-Windows-已签名.zip' } else { 'build/心笔AI-Windows.zip' }
Compress-Archive -LiteralPath $files -DestinationPath $package -Force
if ($Acceptance) {
    go test -c -tags desktop,production,smoke -o build/窗口测试.exe .
    if ($LASTEXITCODE) { throw '桌面验收程序编译失败' }
    Compress-Archive -LiteralPath $package,build/窗口测试.exe,桌面验收.ps1 -DestinationPath build/心笔AI-内部验收.zip -Force
}
Write-Output '构建完成，产物位于 build 目录。'
