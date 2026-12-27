# 心笔AI（heartpen-ai）

> 以心构思、以笔耕耘，持续创作。

心笔AI 是面向短篇、中长篇和长篇小说的对话式创作工作台。Windows 桌面测试版已接入本机存储、章节修订、图谱、记忆、素材及模型服务。浏览器预览仍使用示例数据，刷新后会丢失输入。重要手稿请保留独立副本。

## 运行桌面版

在 Windows x64 上准备 WebView2、Go 1.27.2、Node.js 24 和 pnpm。在仓库根目录执行以下命令。构建脚本直接用 Go 编译 Wails 应用，无需额外安装 Wails 命令行。

```powershell
pnpm install --frozen-lockfile --ignore-scripts
.\构建.ps1
& '.\build\bin\心笔AI.exe'
```

可直接运行程序，也可解压 `build/心笔AI-Windows.zip` 后在解压目录运行 `.\安装.ps1`，安装到当前用户的 `%LOCALAPPDATA%\Programs\心笔AI`。退出应用后再次安装会保留上一版程序。使用 `.\安装.ps1 -Rollback` 切回上一版。程序回滚不更改作品库。

首次打开请从书架新建作品或导入 TXT、Markdown。正文自动保存，按 Ctrl + S 留下可恢复的修订。作品库位于 `%APPDATA%\心笔AI`。在书架选择“备份与恢复”生成独立备份。普通备份含正文、版本、设定、图谱与记忆，不含模型会话、密钥和外部素材。扩展备份可携带有本地及导出授权的素材和不含素材引用的已完成对话。恢复后素材须重新授权，历史对话只供查阅。扩展包按展开后 512 MiB、单条记录小于 96 MiB 限制。两类备份均未加密，恢复会创建新作品。

在模型中心选择 OpenAI、Claude、HTTPS 兼容服务或本地回环地址，填写模型名并测试。云端测试可能计费。密钥存入 Windows 凭据管理器。先选择正文，再从随文对话发起改写，核对实际内容与目的地后确认发送。引用素材需要相符的目的地授权，采纳还需导出授权。日常写作无需模型、网络或 Python。

## 本地 AI 写作

1. 在解压目录或安装目录运行 `.\启动本地写作.ps1`。首次下载 [llama.cpp Windows x64 CPU 引擎](https://github.com/ggml-org/llama.cpp/releases/tag/b13728)和[千问 2.5 0.5B 指令模型](https://modelscope.cn/models/Qwen/Qwen2.5-0.5B-Instruct-GGUF)，共约 520 MB。两者均按固定 SHA-256 校验，保存在脚本旁的“本地写作”目录。此后可断网启动。
2. 等窗口显示 `listening`，进入“模型中心 → 厂商与连接 → 添加连接 → 填入本地千问”，保存并检测。无需密钥，输入和输出单价均为零。可以在“任务模型”中分配给续写，也可以在对话中临时选择。
3. 打开章节，输入续写要求，预览发送范围，生成后按段采纳或撤销。这个小模型适合短段尝试，输入和输出合计最多 8192 个词元。长篇建议选取相关片段。遇到上下文过长时缩短引用，程序不会自动切换到云端。

使用时保持脚本窗口打开，按 Ctrl+C 停止。服务仅绑定 `127.0.0.1:18521`，同机进程可访问，请在可信电脑使用。安装包不含引擎和模型。已有本地兼容服务可直接手填地址与模型名。

## 模型、记忆与素材

- 已保存的连接可点“查询模型列表”读取服务返回的模型 ID。换模型后重新填写单价和上下文窗口。“检测 JSON”将发送一次带格式约束的固定指令，可能收费。只校验本次样例，未验证全部结构化输出能力。Codex CLI 仍手动填写模型，仅检测文本。
- 在改稿审阅或剧情推演中点“拒绝所选”或“拒绝整稿”，记录留在当前作品中，不修改正文。改写和润色的候选段数与原文不同时只能整组处理。该轮对话不再用于后续请求。
- 撤销授权、合并及撤销合并均先预览，凭据两分钟内限用一次。请核对影响再确认。数据变化或预览过期后请重新打开确认框。

- 选择“预览撤销”可检查 AI 采纳涉及的段落、事实和摘要。其他段的后续手改会保留，遇到重叠修改请打开版本历史。费用和预算页支持按账单核对一次实付，保留原估价，硬预算按实付重新计算。
- 作者可在对话里填写本轮原文检索词，最多引用之前已定稿的 5 段，实际发送以预览为准。用“【北境】第十二天”等段首文本区分不同时间线，前章对应时间须在定稿时确认为事实。
- 在对话框勾选“携带本会话最近 6 轮”后，预览会显示符合条件的历史轮数和完整发送内容。换章、改稿、换模型或可见事实变化后，请重新预览。千问预设可在发送前单独请求本机分词，实际计费按回执核对。
- 修改旧章后，在前情摘要页查看受影响章节。锁定内容保留，过期内容停用，确认后可重新定稿或重建。人物成长页支持两章对照，力量体系可核对克制条件，图谱按视角和图层分页。
- 搜索可同时查询本地书单、中文维基文库、Open Library 和 Apple Books 美国目录。取得授权后可以按章预览模型拆书，导出训练语料时需要训练与导出双重许可。撤权不会自动收回已经导出的文件。
- 新增章节时可填写“第一卷/初到江南”一类多级目录并指定插入位置。导出支持连续章节。书架的“仅校验备份”在临时目录试恢复，不改动现有书架。永久删除前请核对章节数与修订数。

- 第二次打开应用会进入只读窗口，可刷新已提交的章节或导出本章。首个窗口关闭后，重新启动应用即可恢复写入权限。切章或正常退出时保留当前版本的光标和选区。旧版升级首次打开会在应用库旁保留 `应用.db.升级前` 快照。
- 在模型中心添加 Codex CLI 时，选择官方 Windows x64 0.163.0 或 0.180.0-alpha.5.1 版 `codex.exe`，填写独立的 OpenAI API 密钥和可用模型。只支持已核验的二进制文件。通道只向 OpenAI Responses 接口发送一次确认内容，不复用 CLI 登录，禁用工具。开启硬预算或纯离线时不可用。运行前需为临时副本留出约 420 MB 磁盘空间。
- 在智能记忆中定稿并勾选事实。前情摘要页可以按当前视角查找相关事实。作者可打开原文，在摘要或一致性检查中发起模型分析。预览含本章全文，确认后才会发送，模型回复须另行核对。
- 灵感素材库支持按章或整书分析已授权的本地资料。关键词与字词重排无需安装模型。向量检索可选用 [BGE 中文小模型](https://huggingface.co/BAAI/bge-small-zh-v1.5)的 [Xenova 量化版](https://huggingface.co/Xenova/bge-small-zh-v1.5)。在程序目录运行 `.\准备向量模型.ps1` 下载并校验约 24 MB 的模型和词表。脚本需要系统 Python 能导入 NumPy 和 ONNX Runtime。本机验证版本为 NumPy 2.5.4、ONNX Runtime 1.31.0。模型文件不随安装包分发。检索时只在本机处理授权卡片，每次最多重排 256 张。

## 前端开发

后续前端统一使用 **React + TypeScript + Vite**。在项目根目录运行 `pnpm install --frozen-lockfile --ignore-scripts` 安装锁定依赖，`pnpm dev` 启动开发服务，`pnpm build` 生成前端构建产物。

新增页面沿用 `src/pages` 与 `src/App.tsx` 中的页面编号。共享状态由 `src/store.tsx` 管理，复用 `src/ui.tsx` 和 `src/styles.css`。

## 后端开发

[后端开发方案](docs/后端开发方案.md) 记录 44 个界面的目标与当前交付边界。桌面端用 Wails 绑定调用 Go，每部作品一个 SQLite 文件。可选的 Python 3 分句进程使用标准库，启用时需能从系统路径找到 `python`。

以下检查在 Windows 上运行。最后一项会用构建好的前端启动隐藏的 WebView2 窗口，使用临时作品库。

```powershell
go test -count=1 ./...
go vet ./...
node 保存测试.mjs
python python/test_worker.py
go test -tags desktop,production,smoke -count=1 -run TestDesktop .
$env:HEARTPEN_TEST_READER='1'
go test -tags desktop,production,smoke -count=1 -run TestDesktop .
Remove-Item Env:HEARTPEN_TEST_READER
```

可选专项测试在运行 Go 测试前设置环境变量。`HEARTPEN_TEST_CODEX` 指定上述程序的绝对路径，仅连接本地模拟服务。`HEARTPEN_TEST_BGE=1` 读取 `build/bin/向量模型` 并在本机推理。`HEARTPEN_TEST_CATALOG=1` 会联网查询公开书目《红楼梦》和《简·爱》。默认测试不请求付费模型。

启动本地千问后，在单独的 PowerShell 窗口设置 `$env:HEARTPEN_TEST_PROVIDER='local'`，运行 `go test -count=1 -v -run '^TestWritingProvider$' .`。测试使用临时作品和固定短句，核对生成、原稿保护、采纳、撤销及用量回执。测试后关闭该终端。

云端验收默认关闭。仅在获准消费的独立测试环境中选择 `openai`、`claude` 或 `codex` 作为 `HEARTPEN_TEST_PROVIDER`，设置 `HEARTPEN_TEST_MODEL`，从安全渠道注入 `HEARTPEN_TEST_API_KEY`，明确设置 `HEARTPEN_TEST_PAID=1` 后单独运行上述测试。Codex 还需指定 `HEARTPEN_TEST_CODEX`。每次运行发起一轮生成，输出上限 96 个词元。请勿把密钥写入仓库或命令历史。

本地向量检索可用独立的 Python 3.14 x64 环境。在仓库根目录运行以下命令，仅影响本次终端启动的程序。离线写作无需安装这些依赖。

```powershell
python -m venv build/向量环境
.\build\向量环境\Scripts\python.exe -m pip install --only-binary=:all: --no-deps -r python/向量依赖.txt
.\build\向量环境\Scripts\python.exe -m pip check
$env:Path = (Resolve-Path build/向量环境/Scripts).Path + ';' + $env:Path
.\build\bin\心笔AI.exe
```

## Windows 发布验收

推送到 `dev` 后，在 [GitHub Actions](https://github.com/sanforever15/heartpen-ai/actions) 找到与提交号一致的“Windows 桌面验收”。仅当该任务成功时，才算通过独立 Windows Server 2025 验收。流程使用未签名包和回滚占位文件，不上传安装包，不调用付费模型。验收会启动安装后的主程序，确认其在临时目录创建数据库、初始化 WebView2 并正常退出。真实旧版升级、消费版 Windows 与中文输入法仍需另测。

- 使用独立终端设置 `$env:HEARTPEN_TEST_NOVEL='full'`，运行 `.\build\窗口测试.exe -test.run=^TestDesktop$ -test.v`，实测百万字合成稿的 100 次切章、保存与素材关键词检索。设为 `cold` 可单测 WebView2 新配置下打开至正文可编辑的耗时。
- 新终端中设置 `$env:HEARTPEN_TEST_GRAPH='1'` 后执行 `go test -tags desktop,production,smoke -count=1 -v -run '^TestDesktop$' .`，测量 20 次翻页，每页 100 条关系、200 个节点。窗口测试使用最新的前端构建产物。
- 执行 `.\构建.ps1 -Acceptance` 同时生成测试版压缩包和 `build/心笔AI-内部验收.zip`。后者仅供内部测试。将它解压到装有 WebView2 的 Windows x64 测试机，退出心笔AI，运行 `.\桌面验收.ps1 -PreviousPackage 'D:\旧版\心笔AI-Windows.zip'`。省略旧包时仅用占位文件验证回滚。测试在临时目录检查安装和程序替换，再通过同次编译的测试程序验证读写与只读窗口。
- 签名构建使用 `.\构建.ps1 -Thumbprint $指纹 -TimestampServer $时间戳地址 -Acceptance`。需在当前用户或本机个人证书库提供带私钥的有效代码签名证书。主程序及三个脚本通过 SHA-256 签名、证书身份与时间戳验证后生成 `build/心笔AI-Windows-已签名.zip`。验收时传入独立核实的 `-Thumbprint $指纹`。默认生成的未签名包限内部测试。

项目采用独立开发路线。其他小说软件仅用于竞品研究，核心业务代码、作品格式和交互设计由项目自主实现。

[阅读实施方案](docs/软件实施方案.md) · 包含 GitHub 竞品调研、技术选型、开发计划与商业发行验收标准。

## 八大功能模块

| 模块 | 主要功能 |
|---|---|
| 创作中心 | 小说管理、目录、章节编辑、版本恢复 |
| AI 对话 | 构思、续写、改写、润色、剧情推演 |
| 世界观 | 国家、宗门、历史、地图、力量体系 |
| 人物中心 | 人物档案、性格、经历、成长轨迹 |
| 知识图谱 | 人际关系、势力、技能、克制关系 |
| 灵感素材库 | 小说搜索、拆书分析、素材检索 |
| 智能记忆 | 前情摘要、伏笔追踪、一致性检查 |
| 模型中心 | 厂商接入、模型切换、费用管理 |

## 软件设计

[桌面兼容性验证](docs/桌面兼容性验证.md) · Wails、Go 与 Python 的实测范围、结果和待验证事项。

[前端页面功能清单](docs/前端页面功能清单.md) · [可筛选的界面设计清单](docs/前端页面功能清单.xlsx)

[设计评审版 PDF](docs/软件设计方案.pdf) · [软件设计方案](docs/软件设计方案.md) · [高清架构图](docs/软件架构图.png) · [可编辑架构图](docs/软件架构图.drawio)

现有架构图及设计评审版 V1.2 保留了此前的 Electron 方案。下一阶段桌面集成与接口开发以[后端开发方案](docs/后端开发方案.md)为准。

![心笔AI 软件架构（V1.2 历史方案）](docs/软件架构图.png)

## 文档规范

心笔AI 的文档正文、标题和说明使用简体中文。仓库首页固定使用 `README.md`，版本记录固定使用 `version.md`，两者均保留英文文件名。其他项目文档使用中文文件名，同一文档的不同格式使用相同的中文名称。产品专名、代码标识和接口名称保留原有拼写。

## 开发约定

日常开发在 `dev` 分支进行，完成改动并验证后自动提交、推送至 `origin/dev`。版本号及递增规则见[版本记录](version.md)。版本文件按项目负责人指定使用 `version.md`，正文使用中文。
