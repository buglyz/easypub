# easypub-mygo

![CI](https://github.com/buglyz/easypub-mygo/actions/workflows/ci.yml/badge.svg)
![Release](https://github.com/buglyz/easypub-mygo/actions/workflows/release.yml/badge.svg)
![Docker](https://github.com/buglyz/easypub-mygo/actions/workflows/docker.yml/badge.svg)

将 TXT 转换为 EPUB 2.0 的现代工具，用 Go 重写自经典工具 [EasyPub](http://sourceforge.net/projects/easypub/)（v1.50），桌面端基于 **[MyGo](https://github.com/egoist/mygo) + [Onevra](https://github.com/oneo-me/onevra)** 纯 Go GPU 原生渲染打造。

目标：与原工具生成的 EPUB 在结构与样式上**字节级对齐**，同时实现**纯 Go 无 cgo、零 WebView / Node.js 运行时依赖、单文件分发**，并覆盖原生桌面端、CLI、WebUI 与 Docker 四种使用形态。

## 桌面端界面预览

### 书籍概览（拖入导入 · 封面与元数据 · 一键生成）
![EasyPub 书籍概览](docs/screenshots/overview.png)

### 章节校对（虚拟化目录 · 短章筛选合并 · 阅读预览与原始行切分）
![EasyPub 章节校对](docs/screenshots/chapters.png)

### 排版样式（中文排版参数 · 所见即所得实时纸张预览）
![EasyPub 排版样式](docs/screenshots/style.png)

## 核心功能

- **TXT → EPUB 2.0（字节级对齐原版 EasyPub）**
  - `mimetype`（不压缩）+ `META-INF/container.xml`
  - `OEBPS/` 下完整生成 `content.opf`、`toc.ncx`、`style.css`、`cover.html`、`book-toc.html`、`chapterN.html`
- **四种使用形态**
  - **原生桌面端（Desktop GUI）**：基于 **MyGo + Onevra** 的纯 Go Native GPU 侧边导航工作台（无 cgo、零 WebView2/WebKitGTK 依赖），五大聚焦页面（书籍概览 / 章节校对 / 排版样式 / 批量转换 / 偏好设置），支持拖拽导入、章节重命名/合并/删章/筛选短章、按行插章、自定义封面、明暗主题切换与带实时进度的批量目录转换
  - **命令行（CLI）**：单文件二进制，适合脚本与 `cron` 批量场景
  - **WebUI**：`easypub serve`，浏览器拖拽上传、在线配参、识别章节与生成下载
  - **Docker**：多架构镜像默认启动 WebUI（`0.0.0.0:8080`）
- **智能章节识别**：自动识别中文小说“第N章”、序、楔子、番外等及英文 `Chapter N`；支持自动识别 / 简易三段式正则 / 完整正则 / 按固定字数 / 整本不分章 / 附加正则
- **编码自动探测**：UTF-8（含/无 BOM）、UTF-16（BE/LE）、GBK、GB18030、Big5
- **中文排版 CSS（老牛样式）**：可调行高、字号、段前距、首行缩进、段落对齐，保留段落首行全角空格缩进，支持空行去除与段间加空行
- **原版配置兼容**：完整兼容原 EasyPub `config.xml` 与 `ereaders.xml`（Nook、SONY PRS-505、老牛方案等）
- **内置纯 Go MOBI 引擎**：基于逆向分析重写原生 MOBI6 打包器，完整支持 `-c0`（无压缩）、`-c1`（PalmDOC LZ77）、`-c2`（HUFF/CDIC 高压缩）、原生 NCX `INDX` 目录索引、封面/插图 JPEG 自动转码与缩略图生成，**免装 `kindlegen`，Windows / Linux / macOS / ARM64 全平台可用**

## 平台支持

| 平台 | 架构 | CLI / WebUI | 原生桌面端（MyGo Native UI） |
|---|---|---|---|
| Windows | amd64 | ✅ 纯静态二进制 | ✅ Direct3D 11 渲染，无需 WebView2 |
| Linux | amd64 / arm64 | ✅ 纯静态二进制 | ✅ OpenGL + GTK 3，无需 WebKitGTK |
| macOS | amd64 / arm64 | ✅ 交叉编译 | ✅ Metal 原生渲染 |

## 安装与构建

### 方式一：直接下载预编译二进制

到 [Releases](https://github.com/buglyz/easypub-mygo/releases) 下载对应平台的产物：
- `easypub-desktop-windows-amd64.exe`（Windows 原生桌面 GUI 版，双击即用）
- `easypub-linux-amd64` / `easypub-linux-arm64`
- `easypub-windows-amd64.exe`（Windows 命令行 / WebUI 版）
- `easypub-darwin-amd64` / `easypub-darwin-arm64`
- `checksums-sha256.txt`

### 方式二：从源码构建

需要 **Go 1.27.3+**（见 `go.mod`，Go 1.21+ 环境设置 `GOTOOLCHAIN=auto` 即可自动拉取，**无需 Node.js / Wails / C 编译器**）。

```bash
# 构建原生桌面端（Windows GUI 子系统，纯 Go 无 cgo）
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/easypub-desktop.exe ./cmd/easypub-desktop

# 构建命令行 + WebUI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/easypub.exe ./cmd/easypub
```

或使用 Makefile：

```bash
make desktop  # 构建 Windows 原生桌面端到 dist/
make all      # 构建 linux/windows/darwin 五平台 CLI/WebUI 到 dist/
make test     # 运行全量单元测试（含无头 Native UI 渲染测试）
```

## 原生桌面端用法（Desktop GUI）

直接双击运行 `easypub-desktop.exe`，或通过命令行传入文件/目录快速打开：

```bash
./easypub-desktop.exe book.txt
./easypub-desktop.exe D:\Books
```

左侧可折叠导航栏划分五个聚焦工作页：
1. **书籍概览**：拖入单个 TXT 自动识别编码与章节，支持书名/作者编辑、自定义 JPG/PNG/WebP/GIF 封面（含默认素雅文字封面预览）及一键生成 EPUB。
2. **章节校对**：左侧虚拟化章节列表（支持数千章流畅滚动、标题搜索、短章一键筛选与批量合并、双击重命名、右键保留/合并入上一章/彻底删除、手动按行插章与分章规则弹窗）；右侧宽敞阅读纸张预览与“原始行号”切分视图。
3. **排版样式**：左侧调整行高、字号、段前距、首行缩进、对齐与 `ereaders.xml` 阅读器字体方案，右侧纸张所见即所得实时刷新。
4. **批量转换**：拖入文件夹自动跳转，支持多核并发、跳过已存在 EPUB、顺带生成 MOBI，并展示实时进度条、Windows 任务栏进度与逐文件转换结果清单。
5. **偏好设置**：配置默认输出目录、KindleGen 路径与压缩参数、短章阈值、窗口置顶及导入/保存兼容原版的 `config.xml`。

## 命令行用法（CLI）

```bash
# 最简转换（在同目录产出 book.epub）
./easypub -i book.txt

# 完整参数
./easypub -i book.txt -o out.epub \
  --title "书名" --author "作者" \
  --config config.xml --ereaders ereaders.xml --font 0 \
  --mobi

# 批量目录转换（支持并发与幂等跳过，适合 cron）
./easypub -i /data/books -o /data/epub --skip-existing -j 0
```

| 选项 | 默认 | 说明 |
|---|---|---|
| `-i` | （必填） | 输入 TXT 路径**或目录**（目录时批量转换其中 `.txt/.utf8/.gbk`） |
| `-o` | 输入同名 `.epub` | 输出 EPUB 路径；目录输入时表示输出目录（默认同输入目录） |
| `--title` | TXT 首行或文件名 | 书名 |
| `--author` | 空 | 作者 |
| `--config` | 自动尝试 `config.xml` | EasyPub 风格 `config.xml` 路径 |
| `--ereaders` | 随 config 目录 | `ereaders.xml` 路径 |
| `--font` | `0` | `ereaders.xml` 中阅读器字体方案索引 |
| `--mobi` | `false` | 同时调用 `kindlegen` 生成 MOBI |
| `--skip-existing` | `false` | 批量模式：目标 EPUB 已存在时跳过 |
| `-j` | `1` | 批量模式：并发转换数（`0` 按 CPU 核数） |
| `--quiet` | `false` | 静默模式 |
| `-version` | | 打印版本 |

## WebUI 与 Docker 部署

```bash
# 本地启动 WebUI（默认监听 http://127.0.0.1:8080）
./easypub serve

# 公网/局域网暴露时建议启用令牌鉴权
EASYPUB_TOKEN=your-secret ./easypub serve -addr 0.0.0.0:8080
```

Docker（镜像默认启动 WebUI，工作目录 `/data`，支持 `linux/amd64` 与 `linux/arm64`）：

```bash
docker run -d --name easypub -p 8080:8080 \
  -e EASYPUB_TOKEN="$(openssl rand -hex 24)" \
  -v "$PWD/data:/data" --restart unless-stopped \
  ghcr.io/buglyz/easypub-mygo:edge
```

或使用仓库内置的 `docker-compose.yml` 与 `deploy/install.sh`（Linux systemd 一键部署脚本）。

## 配置文件与内置 MOBI 引擎

可直接沿用原 EasyPub 的 [`configs/config.xml`](configs/config.xml) 与 [`configs/ereaders.xml`](configs/ereaders.xml)。

开启 `--mobi`（或桌面端「偏好设置」→ 开启 MOBI 输出）后，默认直接使用内置纯 Go MOBI6 引擎（零外部依赖，支持 `-c0` / `-c1` PalmDOC LZ77 / `-c2` HUFF/CDIC，跨平台含 ARM64 与 Docker 容器均可直接产出 `.mobi`）。

## 与原工具对齐情况

以原 EasyPub v1.50 生成的样例 EPUB（含 350 章正文）为基准，以下文件保持**字节级一致**：
- `mimetype`
- `META-INF/container.xml`
- `OEBPS/style.css`（默认配置下）
- `OEBPS/cover.html`（同书名同作者时）
- 各 `OEBPS/chapterN.html` 模板结构与段落格式（`dc:identifier` 按 EPUB 规范每书随机生成）

## 目录结构

```text
easypub/
├── cmd/
│   ├── easypub/              CLI 入口（单本 / 批量目录 / WebUI serve）
│   └── easypub-desktop/      MyGo + Onevra 原生桌面端入口
├── internal/
│   ├── desktop/              桌面端服务层、状态机、5 大聚焦页面与无头 UI 测试
│   ├── batch/                目录批量并发转换（含逐文件实时进度回调）
│   ├── config/               config.xml / ereaders.xml 解析与回写
│   ├── converter/            统一转换核心（桌面端 / CLI / WebUI 共用）
│   ├── css/                  老牛风格 style.css 模板生成
│   ├── txt/                  TXT 解析与正则分章
│   ├── epub/                 EPUB 2.0 打包
│   ├── mobi/                 纯 Go 内置 EPUB → MOBI 引擎（PalmDOC / HUFF-CDIC / INDX / PDB）
│   ├── util/                 编码探测与文本转义
│   └── webui/                WebUI 服务（内嵌静态前端）
├── configs/                  原版兼容的示例 config.xml / ereaders.xml
├── docs/screenshots/         桌面端实机渲染截图
├── deploy/                   Linux systemd 服务单元与安装脚本
├── testdata/                 测试样例 TXT
├── Dockerfile / docker-compose.yml / Makefile
```

## 测试

```bash
go vet ./...
go test -race ./... -count=1
```

覆盖分章、编码探测、CSS 模板、EPUB 打包、配置往返、批量并发与进度回调、WebUI 鉴权与安全防护，以及桌面端业务逻辑与 `mygo/ui.Render` 无头界面渲染测试。
