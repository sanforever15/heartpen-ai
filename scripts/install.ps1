param([switch]$Rollback)
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'Programs\心笔AI'
$exe = Join-Path $root '心笔AI.exe'
$previous = Join-Path $root '上一版.exe'
$known = Join-Path $root '格式3程序校验值.txt'
$source = Join-Path $PSScriptRoot '心笔AI.exe'
$extras = '第三方许可.txt','setup-vector-model.ps1','start-local-model.ps1'
if ($Rollback) {
    $source = $previous
    if (!(Test-Path -LiteralPath $source)) { throw '没有可用的上一版。' }
    $data = Join-Path $env:APPDATA '心笔AI'
    if ((Test-Path -LiteralPath $data) -and (Get-ChildItem -LiteralPath $data -Filter '*.db' -File)) {
        if (!(Test-Path -LiteralPath $known) -or (Get-Content -LiteralPath $known) -notcontains (Get-FileHash -LiteralPath $source).Hash) {
            throw '检测到已有数据库，无法确认上一版支持格式 3。已保留当前程序和作品，请使用兼容版本。'
        }
    }
} elseif ((Get-FileHash -LiteralPath $source).Hash -ne (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'heartpen-ai.sha256') -Raw).Trim()) {
    throw '程序校验失败，请重新获取压缩包。'
} else {
    $hashes = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'checksums.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    foreach ($file in $extras) {
        $path = Join-Path $PSScriptRoot $file
        if (!(Test-Path -LiteralPath $path -PathType Leaf) -or (Get-FileHash -LiteralPath $path).Hash -ne $hashes.$file) {
            throw "$file 校验失败，请重新获取完整压缩包。"
        }
    }
}
if (Get-Process -Name '心笔AI' -ErrorAction SilentlyContinue) { throw '请退出心笔AI后再安装。' }
New-Item -ItemType Directory -Path $root -Force | Out-Null
$temp = Join-Path $root ([guid]::NewGuid().ToString() + '.tmp')
try {
    Copy-Item -LiteralPath $source -Destination $temp
    if (!$Rollback) {
        $hash = (Get-FileHash -LiteralPath $temp).Hash
        if (!(Test-Path -LiteralPath $known) -or (Get-Content -LiteralPath $known) -notcontains $hash) {
            Add-Content -LiteralPath $known -Value $hash -Encoding ASCII
        }
        foreach ($file in $extras) {
            Copy-Item -LiteralPath (Join-Path $PSScriptRoot $file) -Destination $root -Force
        }
    }
    if (Test-Path -LiteralPath $exe) {
        [IO.File]::Replace($temp, $exe, $previous)
    } else {
        [IO.File]::Move($temp, $exe)
    }
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
}
Write-Output "程序已安装至 $exe。作品库保持原位置。"
