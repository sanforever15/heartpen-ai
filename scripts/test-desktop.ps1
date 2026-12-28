# 心笔AI · 桌面验收
param([string]$PreviousPackage, [ValidatePattern('^[a-fA-F0-9]{40}$')][string]$Thumbprint)
$ErrorActionPreference = 'Stop'
$work = Join-Path ([IO.Path]::GetTempPath()) ('心笔验收-' + [guid]::NewGuid())
$source = Join-Path $work '安装包'
$test = Join-Path $PSScriptRoot 'desktop-smoke.test.exe'
$package = if ($Thumbprint) { 'heartpen-ai-windows-signed.zip' } else { 'heartpen-ai-windows.zip' }
$oldPath,$oldData,$oldReader = $env:Path,$env:LOCALAPPDATA,$env:HEARTPEN_TEST_READER
$oldAppData = $env:APPDATA
try {
    Expand-Archive -LiteralPath (Join-Path $PSScriptRoot $package) -DestinationPath $source
    $env:LOCALAPPDATA = $work
    $env:Path = "$env:SystemRoot\System32;$env:SystemRoot"
    $install = Join-Path $source 'install.ps1'
    $notices = Get-Content -LiteralPath (Join-Path $source '第三方许可.txt') -Raw -Encoding UTF8
    foreach ($notice in 'webviewloader/LICENSE','windows/winc/LICENSE','go-common-file-dialog/LICENSE','typescriptify/LICENSE.txt','LICENSE-3RD-PARTY.md','LICENSE-SQLITE','LICENSE-MMAP-GO') {
        if (!$notices.Contains("/$notice】")) { throw "未找到随包许可 $notice" }
    }
    $exe = Join-Path $work 'Programs\心笔AI\心笔AI.exe'
    $current = (Get-FileHash -LiteralPath (Join-Path $source '心笔AI.exe')).Hash
    if ($Thumbprint) {
        foreach ($name in 'install.ps1','start-local-model.ps1','setup-vector-model.ps1','心笔AI.exe') {
            $sig = Get-AuthenticodeSignature -LiteralPath (Join-Path $source $name)
            if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.Thumbprint -ne $Thumbprint -or !$sig.TimeStamperCertificate) {
                throw "签名或时间戳无效 $name"
            }
        }
    } else { Write-Warning '验收未签名的内部测试包。' }
    & $install
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $current) { throw '首次安装校验失败' }
    $env:APPDATA = $work
    # 隐藏窗口没有 MainWindowHandle。只关闭本次启动的进程所拥有的窗口。
    if (!('HeartPenWindow' -as [type])) {
        Add-Type -Name HeartPenWindow -Namespace '' -MemberDefinition @'
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string cls, string title);
[DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
[DllImport("user32.dll")] public static extern bool PostMessage(IntPtr hwnd, uint msg, IntPtr w, IntPtr l);
'@
    }
    $app = Start-Process -FilePath $exe -WorkingDirectory $work -WindowStyle Hidden -PassThru
    try {
        $deadline = (Get-Date).AddSeconds(60)
        do {
            Start-Sleep -Milliseconds 200
            $window = [HeartPenWindow]::FindWindow('wailsWindow','心笔AI')
            [uint32]$owner = 0
            [void][HeartPenWindow]::GetWindowThreadProcessId($window,[ref]$owner)
            if ($app.HasExited) { throw "已安装程序提前退出，退出码 $($app.ExitCode)" }
            if ((Get-Date) -gt $deadline) { throw '编辑器未在 60 秒内完成初始化' }
        } until ($owner -eq $app.Id -and (Test-Path -LiteralPath "$work\心笔AI\应用.db"))
        if (![HeartPenWindow]::PostMessage($window,16,0,0)) { throw '无法向主窗口发送关闭请求' }
        if (!$app.WaitForExit(30000)) { throw '编辑器就绪后关闭超时' }
        if ($app.ExitCode -ne 0) { throw "主程序异常退出，退出码 $($app.ExitCode)" }
        Write-Output '已安装的主程序已启动，在临时目录建库并正常退出。'
    } finally {
        if (!$app.HasExited) { $app.Kill(); $app.WaitForExit() }
        $app.Dispose()
        Start-Sleep -Seconds 1
    }
    if ($PreviousPackage) {
        $old = Join-Path $work '旧包'
        Expand-Archive -LiteralPath $PreviousPackage -DestinationPath $old
        $before = Join-Path $old '心笔AI.exe'
    } else {
        Write-Warning '未指定上一版，使用窗口测试程序作为回滚占位文件。'
        $before = $test
    }
    $previous = (Get-FileHash -LiteralPath $before).Hash
    if ($previous -eq $current) { throw '两个版本完全相同，无法验证回滚。' }
    Copy-Item -LiteralPath $before -Destination $exe -Force
    # 在临时副本内演练配套文件损坏，必须在替换现有程序之前失败。
    $license = Join-Path $source '第三方许可.txt'
    $original = [IO.File]::ReadAllBytes($license)
    [IO.File]::AppendAllText($license,'损坏样本')
    try {
        & $install
        throw '损坏的升级包未被拒绝'
    } catch {
        if ($_.Exception.Message -notlike '*第三方许可.txt*校验失败*') { throw }
    } finally {
        [IO.File]::WriteAllBytes($license,$original)
    }
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $previous) { throw '失败的升级覆盖了原程序' }
    & $install
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $current) { throw '升级校验失败' }
    try {
        & $install -Rollback
        throw '数据库已升级，仍允许切回未知格式的旧程序'
    } catch {
        if ($_.Exception.Message -notlike '*无法确认上一版支持*') { throw }
    }
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $current) { throw '阻止回滚后程序发生变化' }
    $env:APPDATA = Join-Path $work '尚未建库'
    & $install -Rollback
    $env:APPDATA = $work
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $previous) { throw '回滚校验失败' }
    foreach ($env:HEARTPEN_TEST_READER in '0','1','2') {
        $result = & $test '-test.run=^TestDesktop$' '-test.v' '-test.timeout=60s'
        $result
        if ($LASTEXITCODE) { throw "窗口验收失败（只读 $env:HEARTPEN_TEST_READER） $($result -join ' ')" }
    }
    Write-Output "安装、升级、回滚、读写窗口、只读窗口及异常恢复窗口已通过。程序 SHA256 为 $current。"
} finally {
    $env:APPDATA = $oldAppData
    $env:Path,$env:LOCALAPPDATA,$env:HEARTPEN_TEST_READER = $oldPath,$oldData,$oldReader
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
