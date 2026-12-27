# 心笔AI · 启动本地写作
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$root = Join-Path $PSScriptRoot '本地写作'
New-Item -ItemType Directory -Path $root -Force | Out-Null
function Get-HeartPenFile($Name, $Url, $Hash) {
    $path = Join-Path $root $Name
    if (Test-Path -LiteralPath $path) {
        if ((Get-FileHash -LiteralPath $path).Hash -ne $Hash) { throw "文件校验失败，未覆盖 $path" }
        return $path
    }
    Write-Host "正在下载 $Name，首次运行约需 520 MB 流量。"
    $temp = Join-Path $root ([guid]::NewGuid().ToString() + '.tmp')
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $temp -TimeoutSec 1800
        if ((Get-FileHash -LiteralPath $temp).Hash -ne $Hash) { throw "下载校验失败 $Name" }
        [IO.File]::Move($temp, $path)
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
    }
    return $path
}
$zip = Get-HeartPenFile '引擎.zip' 'https://github.com/ggml-org/llama.cpp/releases/download/b13728/llama-b13728-bin-win-cpu-x64.zip' '3E924E1CDF2BBCD260E8E3083F9F16CFFE32E405C8A1C4CBBB6E6231CF2DF139'
$model = Get-HeartPenFile '模型.gguf' 'https://modelscope.cn/models/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/master/qwen2.5-0.5b-instruct-q4_k_m.gguf' '74A4DA8C9FDBCD15BD1F6D01D621410D31C6FC00986F5EB687824E7B93D7A9DB'
$dir = Join-Path $root ([guid]::NewGuid().ToString())
try {
    Expand-Archive -LiteralPath $zip -DestinationPath $dir
    Write-Host '正在启动本机千问。看到 listening 后，在模型中心添加连接并选择“填入本地千问”。按 Ctrl+C 停止。'
    & (Join-Path $dir 'llama-server.exe') -m $model --host 127.0.0.1 --port 18521 --alias heartpen-qwen --offline --no-ui --no-slots --no-cache-prompt --no-mmproj --no-agent --cors-origins localhost -c 8192 -np 1
    if ($LASTEXITCODE) { throw '引擎已异常退出，请检查系统兼容性和端口 18521。' }
} finally {
    if (Test-Path -LiteralPath $dir) { Remove-Item -LiteralPath $dir -Recurse -Force }
}
