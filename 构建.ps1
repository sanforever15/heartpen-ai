$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
pnpm exec tsc --noEmit
if ($LASTEXITCODE) { throw '前端类型检查失败' }
pnpm build
if ($LASTEXITCODE) { throw '前端构建失败' }
New-Item -ItemType Directory -Path build/bin -Force | Out-Null
go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o build/bin/心笔AI.exe .
if ($LASTEXITCODE) { throw '桌面构建失败' }
(Get-FileHash -LiteralPath build/bin/心笔AI.exe).Hash | Set-Content build/bin/程序校验值.txt -Encoding ASCII
Copy-Item -LiteralPath 安装.ps1,准备向量模型.ps1 -Destination build/bin
$licenses = 'build/bin/第三方许可.txt'
$modules = go list -deps -tags desktop,production -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Dir}}{{end}}{{end}}' .
if ($LASTEXITCODE) { throw '无法枚举 Go 模块' }
$items = @("Go|$(go env GOROOT)") + @($modules | Where-Object { $_ } | Sort-Object -Unique)
foreach ($name in 'react','react-dom','lucide-react') { $items += "$name|node_modules/$name" }
$scheduler = node -p "require.resolve('scheduler', {paths:[require.resolve('react-dom')]})" | Split-Path
$items += "scheduler|$scheduler"
$notices = foreach ($item in $items) {
    $name,$dir = $item.Split('|')
    $files = Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICENSE|NOTICE|COPYING)(\..*)?$' }
    if (!$files) { throw "无法找到许可文件 $name" }
    "【$name】"
    foreach ($file in $files) { Get-Content -LiteralPath $file.FullName -Encoding UTF8 -Raw }
}
$notices | Set-Content $licenses -Encoding UTF8
Compress-Archive -LiteralPath build/bin/心笔AI.exe,build/bin/程序校验值.txt,build/bin/安装.ps1,build/bin/准备向量模型.ps1,build/bin/第三方许可.txt -DestinationPath build/心笔AI-Windows.zip -Force
Write-Output '构建完成，产物位于 build 目录。'
