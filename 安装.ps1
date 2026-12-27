param([switch]$Rollback)
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'Programs\心笔AI'
$exe = Join-Path $root '心笔AI.exe'
$previous = Join-Path $root '上一版.exe'
$source = Join-Path $PSScriptRoot '心笔AI.exe'
if ($Rollback) {
    $source = $previous
    if (!(Test-Path -LiteralPath $source)) { throw '没有可用的上一版。' }
} elseif ((Get-FileHash -LiteralPath $source).Hash -ne (Get-Content -LiteralPath (Join-Path $PSScriptRoot '程序校验值.txt') -Raw).Trim()) {
    throw '程序校验失败，请重新获取压缩包。'
}
if (Get-Process -Name '心笔AI' -ErrorAction SilentlyContinue) { throw '请退出心笔AI后再安装。' }
New-Item -ItemType Directory -Path $root -Force | Out-Null
$temp = Join-Path $root ([guid]::NewGuid().ToString() + '.tmp')
try {
    Copy-Item -LiteralPath $source -Destination $temp
    if (Test-Path -LiteralPath $exe) {
        [IO.File]::Replace($temp, $exe, $previous)
    } else {
        [IO.File]::Move($temp, $exe)
    }
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
}
Copy-Item -LiteralPath (Join-Path $PSScriptRoot '第三方许可.txt') -Destination $root -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot '准备向量模型.ps1') -Destination $root -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot '启动本地写作.ps1') -Destination $root -Force
Write-Output "程序已安装至 $exe。作品库保持原位置。"
