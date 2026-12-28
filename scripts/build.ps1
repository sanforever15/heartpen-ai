param(
    [ValidatePattern('^[a-fA-F0-9]{40}$')][string]$Thumbprint,
    [ValidatePattern('^https?://[^\s]+$')][string]$TimestampServer,
    [switch]$Acceptance
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -LiteralPath $PSScriptRoot
Set-Location -LiteralPath $repo
if ($Thumbprint -or $TimestampServer) {
    if (!$Thumbprint -or !$TimestampServer) { throw '签名构建须同时指定代码签名证书指纹和时间戳服务。' }
    $cert = Get-ChildItem Cert:\CurrentUser\My,Cert:\LocalMachine\My -CodeSigningCert |
        Where-Object { $_.Thumbprint -eq $Thumbprint -and $_.HasPrivateKey -and $_.NotBefore -le (Get-Date) -and $_.NotAfter -gt (Get-Date) } |
        Select-Object -First 1
    if (!$cert) { throw '未找到指定的有效代码签名证书及私钥，已停止构建。' }
}
pnpm -C frontend exec tsc --noEmit
if ($LASTEXITCODE) { throw '前端类型检查失败' }
pnpm -C frontend build
if ($LASTEXITCODE) { throw '前端构建失败' }
New-Item -ItemType Directory -Path build/bin -Force | Out-Null
go -C backend build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o ../build/bin/心笔AI.exe .
if ($LASTEXITCODE) { throw '桌面构建失败' }
$files = @('build/bin/心笔AI.exe','build/bin/install.ps1','build/bin/setup-vector-model.ps1','build/bin/start-local-model.ps1')
Copy-Item -LiteralPath scripts/install.ps1,scripts/setup-vector-model.ps1,scripts/start-local-model.ps1 -Destination build/bin -Force
if ($Thumbprint) {
    foreach ($file in $files) {
        Set-AuthenticodeSignature -LiteralPath $file -Certificate $cert -HashAlgorithm SHA256 -TimestampServer $TimestampServer | Out-Null
        $sig = Get-AuthenticodeSignature -LiteralPath $file
        if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.Thumbprint -ne $Thumbprint -or !$sig.TimeStamperCertificate) {
            throw "签名或时间戳验证失败，停止打包 $file"
        }
    }
} else { Write-Warning '正在生成未签名的测试包。' }
(Get-FileHash -LiteralPath build/bin/心笔AI.exe).Hash | Set-Content build/bin/heartpen-ai.sha256 -Encoding ASCII
$licenses = 'build/bin/第三方许可.txt'
$modules = go -C backend list -deps -tags desktop,production -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}}|{{.Module.Dir}}|{{.Dir}}{{end}}{{end}}' .
if ($LASTEXITCODE) { throw '无法枚举 Go 模块' }
$items = @("Go@$(go env GOVERSION)|$(go env GOROOT)")
foreach ($module in $modules) {
    if (!$module) { continue }
    $name,$root,$dir = $module.Split('|')
    $items += "$name|$root"
    # 部分子包带有独立的授权文件，沿实际编译路径查到模块根。
    while ($dir.StartsWith($root + '\')) {
        $relative = $dir.Substring($root.Length+1).Replace('\','/')
        $items += "$name/$relative|$dir|子包"
        $dir = Split-Path -LiteralPath $dir
    }
}
$scheduler = node -p "require.resolve('scheduler', {paths:[require.resolve('react-dom', {paths:['./frontend']})]})" | Split-Path
if ($LASTEXITCODE -or !$scheduler) { throw '未找到 React 调度器' }
foreach ($dir in 'frontend/node_modules/react','frontend/node_modules/react-dom','frontend/node_modules/lucide-react',$scheduler) {
    $pkg = Get-Content -LiteralPath (Join-Path $dir 'package.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    $items += "$($pkg.name)@$($pkg.version)|$dir"
}
$notices = foreach ($item in ($items | Sort-Object -Unique)) {
    $name,$dir,$child = $item.Split('|')
    $licenseFiles = Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICENSE|NOTICE|COPYING)([.-].*)?$' }
    if (!$licenseFiles -and !$child) { throw "无法找到许可文件 $name" }
    foreach ($file in $licenseFiles) {
        if (!$file.Length) { throw "许可文件为空 $name" }
        "【$name/$($file.Name)】"
        Get-Content -LiteralPath $file.FullName -Encoding UTF8 -Raw
    }
}
$notices | Set-Content $licenses -Encoding UTF8
$manifest = 'build/bin/checksums.json'
$hashes = [ordered]@{}
foreach ($file in $licenses,'build/bin/setup-vector-model.ps1','build/bin/start-local-model.ps1') {
    $hashes[(Split-Path $file -Leaf)] = (Get-FileHash -LiteralPath $file).Hash
}
[IO.File]::WriteAllText((Join-Path $repo $manifest),($hashes | ConvertTo-Json))
$files += 'build/bin/heartpen-ai.sha256',$licenses,$manifest
$package = if ($Thumbprint) { 'build/heartpen-ai-windows-signed.zip' } else { 'build/heartpen-ai-windows.zip' }
Compress-Archive -LiteralPath $files -DestinationPath $package -Force
if ($Acceptance) {
    go -C backend test -c -tags desktop,production,smoke -o ../build/desktop-smoke.test.exe .
    if ($LASTEXITCODE) { throw '桌面验收程序编译失败' }
    Compress-Archive -LiteralPath $package,build/desktop-smoke.test.exe,scripts/test-desktop.ps1 -DestinationPath build/heartpen-ai-acceptance.zip -Force
}
Write-Output '构建完成，产物位于 build 目录。'
