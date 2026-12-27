$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot '向量模型'
New-Item -ItemType Directory -Path $root -Force | Out-Null
$base = 'https://huggingface.co/Xenova/bge-small-zh-v1.5/resolve/75c43b069aac4d136ba6bc1122f995fedcfd2781'
function Install-HeartPenModelFile($RemoteName,$LocalName,$Expected) {
    $target = Join-Path $root $LocalName
    if (Test-Path -LiteralPath $target) {
        if ((Get-FileHash -LiteralPath $target).Hash -eq $Expected) { return }
        throw "已有文件与指定版本不符，未覆盖 $target"
    }
    $temp = Join-Path $root ([guid]::NewGuid().ToString() + '.tmp')
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$RemoteName" -OutFile $temp -TimeoutSec 120
        if ((Get-FileHash -LiteralPath $temp).Hash -ne $Expected) { throw '向量模型校验失败' }
        [IO.File]::Move($temp,$target)
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
    }
}
Install-HeartPenModelFile 'vocab.txt' 'vocab.txt' '45BBAC6B341C319ADC98A532532882E91A9CEFC0329AA57BAC9AE761C27B291C'
Install-HeartPenModelFile 'onnx/model_quantized.onnx' 'model.onnx' '15B717C382BCB518BA457B93EA6850EDE7F4F1CD8937454AA06972366CD19BCC'
python -I -c "import numpy, onnxruntime"
if ($LASTEXITCODE) {throw '请检查 Python 环境中的 numpy 和 onnxruntime。'}
Write-Output '中文向量模型已就绪。素材卡检索时选择“中文向量模型 · BGE”即可。'
