# DocBridge

一个轻量的 `DOCX <-> Markdown` 桌面应用，使用 `Go + Walk` 构建 Windows 原生桌面界面，使用 `Pandoc` 负责双向转换，适合打包成可分发的 exe。

## 功能

- 自动识别输入类型：`.docx`、`.md`、`.markdown`
- 支持单文件转换
- 支持选择整个文件夹批量转换
- 支持递归扫描子文件夹
- `DOCX -> Markdown` 自动抽取图片到同名 `_media` 文件夹
- `Markdown -> DOCX` 支持指定参考样式文档 `reference.docx`
- 可指定输出目录
- 可选择是否覆盖已有文件

## 为什么选 Go + Walk

- 可直接打包成独立桌面应用，分发简单
- 启动快，资源占用低
- Walk 是 Windows 原生 GUI，纯 Go、体积轻、构建链路简单
- 对当前这个“本地文档转换工具”场景，比 Electron 一类方案更轻量

## 转换保真策略

“格式完全不变”对于 `DOCX` 和 `Markdown` 这种能力边界差异很大的格式来说，工程上很难做到 100% 无损。这个项目采用的是当前更稳妥的方案：

- 底层使用 [Pandoc](https://pandoc.org/) 处理双向转换
- `Markdown -> DOCX` 可以挂载一个参考样式文档，尽量保持字体、段落、页边距、标题层级等风格
- `DOCX -> Markdown` 会保留 Pandoc 可表达的结构、表格、图片、标题、列表、粗斜体等内容

如果你的目标是“尽可能保留版式和样式”，这套方案比纯手写解析器更可靠，也更便于分发。

## 目录结构

```text
.
├── go.mod
├── main.go
├── internal
│   ├── converter
│   │   ├── service.go
│   │   └── service_test.go
│   └── ui
│       └── app.go
└── scripts
    ├── build.ps1
    └── package-example.ps1
```

## 依赖

### 1. Go

建议安装 Go 1.22 或更高版本。

说明：当前桌面端实现面向 Windows。

### 2. Pandoc

应用支持以下几种方式定位 `pandoc`：

- 系统 `PATH` 中已有 `pandoc`
- 在应用设置中手动指定 `pandoc.exe`
- 将 `pandoc.exe` 放到应用运行目录
- 将 `pandoc.exe` 放到 `tools/pandoc/pandoc.exe`

Pandoc 官方安装说明：

- [Pandoc 安装文档](https://pandoc.org/installing.html)

## 开发运行

```powershell
go mod tidy
go run .
```

## 构建 Windows 可分发版本

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
```

构建产物默认输出到：

```text
.\dist\DocBridge.exe
```

如果要把 `pandoc.exe` 一起分发，可以放到：

```text
.\tools\pandoc\pandoc.exe
```

构建脚本会自动把它复制到 `dist` 目录。

## 打包建议

推荐的 Windows 分发目录结构：

```text
dist
├── DocBridge.exe
├── DocBridge.exe.manifest
└── pandoc.exe
```

用户拿到后可直接双击运行。

## 后续可增强点

- 拖拽文件到窗口直接转换
- 任务队列取消 / 重试
- 转换预设管理
- 自定义 Markdown 风格模板
- macOS / Linux 构建脚本
