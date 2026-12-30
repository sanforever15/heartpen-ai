# 心笔AI（heartpen-ai）

> 以心构思、以笔耕耘，持续创作。

心笔AI 是面向短篇、中长篇和长篇小说的对话式创作工作台。Windows 桌面测试版已接入本机存储、章节修订、图谱、记忆、素材及模型服务。浏览器预览仍使用示例数据，刷新后会丢失输入。重要手稿请保留独立副本。

## 目录导航

| 目录 | 内容 | 常用入口 |
|---|---|---|
| [frontend/](frontend/) | React 页面、样式、依赖和保存测试 | [页面](frontend/src/pages/) · [应用入口](frontend/src/App.tsx) |
| [backend/](backend/) | Go 桌面程序、业务逻辑、测试及可选 Python 计算进程 | [页面](backend/pages/) · [桌面入口](backend/main.go) · [Python 进程](backend/python/) |
| [scripts/](scripts/) | 构建、安装、模型准备和桌面验收脚本 | [构建脚本](scripts/build.ps1) · [安装脚本](scripts/install.ps1) |
| [docs/](docs/) | 设计方案、架构图、页面清单和验收记录 | [开发方案](docs/后端开发方案.md) · [验收矩阵](docs/后端验收矩阵.md) |
| `build/` | 本机生成的程序、压缩包和测试环境，不提交到仓库 | `build/bin/心笔AI.exe` |

工程目录、源码、测试、脚本及代码标识符采用含义明确的英文名称，遵循各语言和工具的命名惯例。文档名称、正文和界面文案使用中文。根目录保留 `README.md` 和 `version.md`。

前后端使用相同的模块目录名，页面对应的 Go 测试与实现放在一起。可直接打开[页面与后端对照](docs/后端开发方案.md#页面与后端对照)。例如 C04 大纲与目录对应 [Outline.tsx](frontend/src/pages/creation/Outline.tsx) 和 [outline.go](backend/pages/creation/outline.go)。前端各模块的 `Demo.tsx` 供浏览器演示使用，桌面版入口在 `App.tsx` 的 `DESKTOP_VIEWS` 中。

下方开发命令均从仓库根目录执行。Vite 将网页写入 `backend/dist/`，Go 编译时将其嵌入桌面程序。此目录会在前端构建时清空。

## 内部开发版创作流程

在「创作中心 → 大纲与目录」填写全书总纲、卷纲、章纲和场景。卷纲按完整卷名共享。修改卷名后，未关联的卷纲仍可在总纲下方查看。拆章时先选原章保留的段数，核对两侧原文，再确认新章标题。原章保留拆分前的历史稿。章纲、场景和证据留在原章，拆分后请重新核对。

作者对话默认引用当前规划，可在预览前关闭。续写跳过章末空行，空章可引用紧邻上一章有效定稿的最后一个非空段落，最多 500 字。切换本轮模型后，可对符合条件的历史回答重新预览原指令，确认发送后并排查看结果。

**备份兼容性**　从 0.20.0 起，保存过规划的作品使用备份格式 3，请用本版或更新版本恢复。未创建规划表的作品沿用备份格式 2。旧版程序生成备份时无法包含新增的规划内容。

## 运行桌面版

在 Windows x64 上准备 WebView2、Go 1.27.2、Node.js 24 和 pnpm。在仓库根目录执行以下命令。构建脚本直接用 Go 编译 Wails 应用，无需额外安装 Wails 命令行。

```powershell
pnpm -C frontend install --frozen-lockfile --ignore-scripts
.\scripts\build.ps1
& '.\build\bin\心笔AI.exe'
```

可直接运行程序，也可解压 `build/heartpen-ai-windows.zip` 后在解压目录运行 `.\install.ps1`，安装到当前用户的 `%LOCALAPPDATA%\Programs\心笔AI`。退出应用后再次安装会保留上一版程序。`.\install.ps1 -Rollback` 只切换程序。已有数据库时只允许切回本机安装记录中支持格式 3 的版本。

**从 0.12.0 及更早版本升级前，请先备份作品。** 0.13.0 首次读写时升级应用库和作品库，分别保留 `应用.db.升级前` 和 `作品编号.db.记忆升级前`。同名快照已存在时，新快照追加随机后缀。旧程序无法读取格式 3。升级或恢复旧备份后，请在智能记忆中重新核对并保存读者和人物视角摘要。

应用库无法打开时，程序转入只读恢复，可选择其他作品目录并导出完整作品。单部作品缺稿、段落结构损坏或字数不符时，书架标记异常，停止全书导出和备份。可选“只读导出抢救副本”，按目录保留可读段落并标记异常。抢救副本只含正文，请保留原库和快照，优先从 `.heartpen` 备份恢复为新作品。

从 0.15.0 起，两类备份写入前都会在临时目录试恢复，包括检查历史修订。请为恢复后的作品预留磁盘空间。人物合并期间的别名和描述会随撤销合并一起撤销。若旧版曾在合并后的章节修改人物，请复核独立档案中是否残留合并信息。

从 0.16.0 起，合并人物或移动章节造成互斥归属时，操作会自动回滚。旧作品若提示归属冲突，请在相应章节切换到作者视角，打开“智能记忆 → 一致性检查”，核对两条关系的起止章节。旧版中已经改写的关系端点与事件参与者请对照备份复核。

从 0.17.0 起，编辑合并前的人物请切换至对应章节，重新打开独立档案。绑定证据的草稿改动后，从相关设定生效章起的摘要须重新核对。升级前已混入独立档案的别名、描述和旧摘要仍需人工复核。备份若提示设定或记忆记录损坏，请保留原库和已有备份，另行导出可读正文。

从 0.18.0 起，调序和恢复备份时会核对人物登场、合并和后续档案版本的顺序。旧作品若提示合并时间异常，请保留原库，在双方均已登场的章节打开目标人物，撤销合并后核对关系，再重新备份。AI 改稿撤销预览包含受草稿证据影响的后章摘要。若摘要有变动，请重新预览。

从 0.19.0 起，合并章和后续合并版本还须在双方最新档案的有效期内，结束章当天仍有效。来源人物过期后，请重新打开目标人物再编辑独立档案。自动保存或手动留档超时后，以同一操作号重试会返回首次保存结果。旧版操作若提示缺少保存回执，请先另存未保存的文字，再重新加载核对现稿。

首次打开请从书架新建作品或导入 TXT、Markdown。正文自动保存，按 Ctrl + S 留下可恢复的修订。作品库位于 `%APPDATA%\心笔AI`。在书架选择“备份与恢复”生成独立备份。普通备份含正文、版本、设定、图谱与记忆，不含模型会话、密钥和外部素材。扩展备份可携带有本地及导出授权的素材和不含素材引用的已完成对话。自 0.23.43 起，扩展备份同时保留这些对话的收藏指令。恢复后素材须重新授权，收藏指令可核对后复用，原回复只供查阅。扩展包按展开后 512 MiB、单条记录小于 96 MiB 限制。两类备份均未加密，恢复会创建新作品。

在模型中心选择 OpenAI、Claude、HTTPS 兼容服务或本地回环地址，填写模型名并测试。云端测试可能计费。密钥存入 Windows 凭据管理器。先选择正文，再从随文对话发起改写，核对实际内容与目的地后确认发送。引用素材需要相符的目的地授权，采纳还需导出授权。日常写作无需模型、网络或 Python。

## 本地 AI 写作

1. 在解压目录或安装目录运行 `.\start-local-model.ps1`。首次下载 [llama.cpp Windows x64 CPU 引擎](https://github.com/ggml-org/llama.cpp/releases/tag/b13728)和[千问 2.5 0.5B 指令模型](https://modelscope.cn/models/Qwen/Qwen2.5-0.5B-Instruct-GGUF)，共约 520 MB。两者均按固定 SHA-256 校验，保存在脚本旁的“本地写作”目录。此后可断网启动。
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
- 灵感素材库支持按章或整书分析已授权的本地资料。关键词与字词重排无需安装模型。向量检索可选用 [BGE 中文小模型](https://huggingface.co/BAAI/bge-small-zh-v1.5)的 [Xenova 量化版](https://huggingface.co/Xenova/bge-small-zh-v1.5)。在程序目录运行 `.\setup-vector-model.ps1` 下载并校验约 24 MB 的模型和词表。脚本需要系统 Python 能导入 NumPy 和 ONNX Runtime。本机验证版本为 NumPy 2.5.4、ONNX Runtime 1.31.0。模型文件不随安装包分发。检索时只在本机处理授权卡片，每次最多重排 256 张。

## 前端开发

后续前端统一使用 **React + TypeScript + Vite**。在项目根目录运行 `pnpm -C frontend install --frozen-lockfile --ignore-scripts` 安装锁定依赖，`pnpm -C frontend dev` 启动开发服务，`pnpm -C frontend build` 生成前端构建产物。

新增页面沿用 `frontend/src/pages` 与 `frontend/src/App.tsx` 中的页面编号。共享状态由 `frontend/src/store.tsx` 管理，复用 `frontend/src/ui.tsx` 和 `frontend/src/styles.css`。

## 后端开发

[后端开发方案](docs/后端开发方案.md) 记录 44 个界面的目标与当前交付边界。桌面端用 Wails 绑定调用 Go，每部作品一个 SQLite 文件。可选的 Python 3 分句进程使用标准库，启用时需能从系统路径找到 `python`。

以下检查在 Windows 上运行。最后一项会用构建好的前端启动隐藏的 WebView2 窗口，使用临时作品库。

```powershell
go -C backend test -count=1 ./...
go -C backend vet ./...
node frontend/editor-save.test.mjs
python backend/python/test_worker.py
go -C backend test -tags desktop,production,smoke -count=1 -run TestDesktop .
$env:HEARTPEN_TEST_READER='1'
go -C backend test -tags desktop,production,smoke -count=1 -run TestDesktop .
Remove-Item Env:HEARTPEN_TEST_READER
```

可选专项测试在运行 Go 测试前设置环境变量。`HEARTPEN_TEST_CODEX` 指定上述程序的绝对路径，仅连接本地模拟服务。`HEARTPEN_TEST_BGE=1` 读取 `build/bin/向量模型` 并在本机推理。`HEARTPEN_TEST_CATALOG=1` 会联网查询公开书目《红楼梦》和《简·爱》。默认测试不请求付费模型。

启动本地千问后，在单独的 PowerShell 窗口设置 `$env:HEARTPEN_TEST_PROVIDER='local'`，运行 `go -C backend test -count=1 -v -run '^TestWritingProvider$' ./pages/models`。测试使用临时作品和固定短句，核对生成、原稿保护、采纳、撤销及用量回执。测试后关闭该终端。

云端验收默认关闭。仅在获准消费的独立测试环境中选择 `openai`、`claude` 或 `codex` 作为 `HEARTPEN_TEST_PROVIDER`，设置 `HEARTPEN_TEST_MODEL`，从安全渠道注入 `HEARTPEN_TEST_API_KEY`，明确设置 `HEARTPEN_TEST_PAID=1` 后单独运行上述测试。Codex 还需指定 `HEARTPEN_TEST_CODEX`。每次运行发起一轮生成，输出上限 96 个词元。请勿把密钥写入仓库或命令历史。

本地向量检索可用独立的 Python 3.14 x64 环境。在仓库根目录运行以下命令，仅影响本次终端启动的程序。离线写作无需安装这些依赖。

```powershell
python -m venv build/vector-venv
.\build\vector-venv\Scripts\python.exe -m pip install --only-binary=:all: --no-deps -r backend/python/requirements-vector.txt
.\build\vector-venv\Scripts\python.exe -m pip check
$env:Path = (Resolve-Path build/vector-venv/Scripts).Path + ';' + $env:Path
.\build\bin\心笔AI.exe
```

## Windows 发布验收

推送到 `dev` 后，在 [GitHub Actions](https://github.com/sanforever15/heartpen-ai/actions) 找到与提交号一致的“Windows 桌面验收”。仅当该任务成功时，才算通过独立 Windows Server 2025 验收。流程使用未签名包和回滚占位文件，不上传安装包，不调用付费模型。验收会启动安装后的主程序，确认其在临时目录创建数据库、初始化 WebView2 并正常退出。真实旧版升级、消费版 Windows 与中文输入法仍需另测。

- 使用独立终端设置 `$env:HEARTPEN_TEST_NOVEL='full'`，运行 `.\build\desktop-smoke.test.exe -test.run=^TestDesktop$ -test.v`，实测百万字合成稿的 100 次切章、保存与素材关键词检索。设为 `cold` 可单测 WebView2 新配置下打开至正文可编辑的耗时。
- 将同一变量设为 `selection`，运行上述命令验证长选区核对、返回正文定位、延迟预览失效和重新预览。该测试使用临时作品，不调用模型生成。
- 新终端中设置 `$env:HEARTPEN_TEST_GRAPH='1'` 后执行 `go -C backend test -tags desktop,production,smoke -count=1 -v -run '^TestDesktop$' .`，测量 20 次翻页，每页 100 条关系、200 个节点。窗口测试使用最新的前端构建产物。
- 执行 `.\scripts\build.ps1 -Acceptance` 同时生成测试版压缩包和 `build/heartpen-ai-acceptance.zip`。后者仅供内部测试。将它解压到装有 WebView2 的 Windows x64 测试机，退出心笔AI，运行 `.\test-desktop.ps1 -PreviousPackage 'D:\旧版\heartpen-ai-windows.zip'`。省略旧包时仅用占位文件验证回滚。测试在临时目录检查安装和程序替换，再通过同次编译的测试程序验证读写与只读窗口。
- 签名构建使用 `.\scripts\build.ps1 -Thumbprint $thumbprint -TimestampServer $timestampServer -Acceptance`。需在当前用户或本机个人证书库提供带私钥的有效代码签名证书。主程序及三个脚本通过 SHA-256 签名、证书身份与时间戳验证后生成 `build/heartpen-ai-windows-signed.zip`。验收时传入独立核实的 `-Thumbprint $thumbprint`。默认生成的未签名包限内部测试。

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

[后端验收矩阵](docs/后端验收矩阵.md) · 44 个界面的后端验收条件、对应测试和待验证的发行事项。

[桌面兼容性验证](docs/桌面兼容性验证.md) · Wails、Go 与 Python 的实测范围、结果和待验证事项。

[前端页面功能清单](docs/前端页面功能清单.md) · [可筛选的界面设计清单](docs/前端页面功能清单.xlsx)

[设计评审版 PDF](docs/软件设计方案.pdf) · [软件设计方案](docs/软件设计方案.md) · [高清架构图](docs/软件架构图.png) · [可编辑架构图](docs/软件架构图.drawio)

现有架构图及设计评审版 V1.2 保留了此前的 Electron 方案。下一阶段桌面集成与接口开发以[后端开发方案](docs/后端开发方案.md)为准。

![心笔AI 软件架构（V1.2 历史方案）](docs/软件架构图.png)

## 文档规范

心笔AI 的文档正文、标题和说明使用简体中文。仓库首页固定使用 `README.md`，版本记录固定使用 `version.md`，两者均保留英文文件名。其他项目文档使用中文文件名，同一文档的不同格式使用相同的中文名称。产品专名、代码标识和接口名称保留原有拼写。

## 开发约定

日常开发在 `dev` 分支进行，完成改动并验证后自动提交、推送至 `origin/dev`。版本号及递增规则见[版本记录](version.md)。版本文件按项目负责人指定使用 `version.md`，正文使用中文。
