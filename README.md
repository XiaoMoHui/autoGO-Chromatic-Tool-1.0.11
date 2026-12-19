# AutoGo 图色助手

一个基于 Fyne 的 AutoGo 图色辅助工具，用于从 Android 设备通过adb连接进行截图或从本地图片中取色、生成图色相关代码，并辅助查看 Android 节点与应用信息。

> 说明：
- 此代码是基于用户 https://github.com/Dasongzi1366 在群里发布的源码进行开发和维护、 页面布局参考了 懒人精灵的抓抓工具 页面布局。
- 欢迎提issue，等待大佬提pr
- 帮帮孩子点点star✨，谢谢了

## 功能

- 图片处理：Android 设备截图、虚拟屏截图、本地图片拖入、本地图片载入、保存、旋转、裁剪、缩放查看(ctrl+滚轮)。
  - 保存：按当前选中标签页保存其图像（原图标签保存原图，裁剪标签保存裁剪后的图片）。
  - 裁剪：按左侧「范围」中的当前坐标裁剪当前图像，并打开到新标签页。
- 图色取点：手动取色、范围框选（框选后可拖动边框/角点二次调整范围，拖动范围内部可整体移动）、点阵模式、自动取色（智能取色：第 1 个点固定为范围中心点，其余点优先选取边缘/角点/高对比/稀有颜色并兼顾空间与颜色分布；根据首点优化取色：以第一个取色点为基准，在当前范围内选取靠近基准且结构明显的多点组合）。自动取色会直接使用当前范围，未设置范围时才进入框选。
- 代码辅助：生成并复制 AutoGo 图色代码，支持找色测试、代码测试和生成参数格式配置。
- 节点工具：抓取 Android UI 节点，搜索节点，勾选属性并生成 / 复制 `uiacc` 代码。
- App 信息：查询已安装应用，复制应用名称、包名、启动界面和其它界面名称。
- 字库制作：从主窗口选区或本地图片制作点阵字库，支持自动取色、分割预览、相似度匹配字库、选中入库、导入、导出和复制字库内容。
- 配置：自定义快捷键（非常自由）、点阵参数、日志开关、内置/自定义配色方案。
- 双击选点可以选中对应的选点参数， 点击对应的参数列表可以闪烁对应的选点。
- 节点选中后如果不移动继续点击鼠标默认选中它的父节点

### 字库制作页面优化

- 三栏布局：左侧为图片来源、自动取色、裁剪和参数设置；中间显示原图 / 当前裁剪图与二值化预览 / 分割框；右侧显示分割结果和字库内容。
- 自动取色：可直接分析当前图片估计文字色和偏色容差；支持右键添加最多 5 个自动参考点，让自动取色更贴近目标文字颜色。
- 预览操作：原图和二值化预览都支持拖动画布、Ctrl+滚轮缩放；原图区域支持放大镜、Ctrl+左键手动取色。
- 字库匹配：支持设置最低相似度，并点击“匹配字库文字”将分割结果与已导入字库进行模板相似度匹配。
- 选中入库：分割结果可逐行勾选，支持全选 / 全不选，只把选中的字符添加到字库，避免一股脑全部入库。
- 字库管理：支持搜索字库内容，导入、导出、复制和清空字库。
- 窗口体验：字库制作窗口已改为单窗口复用，重复点击按钮会聚焦已有窗口；窗口宽度和右侧栏 split 比例会写入配置，下次打开自动恢复。

## 缺陷
- 目前只测试了windows系统,其他系统未测试
- IOS设备暂不支持截图（有设备的可以自行测试实现）

## 截图

- 主界面

![主界面截图](docs/images/main.png)

- 颜色配置页面

![配色配置截图](docs/images/color-settings.png)

- 节点工具布局展示

![节点工具截图](docs/images/node-tool.png)



## 运行

Windows amd64 直接启动（自动启用内置 OpenCV 找图后端）：

```bash
go run .
```

Windows amd64 下，GoLand 使用普通 Go Build / Go Run 配置即可运行和调试找图功能：运行类型选择 Package，包路径为 `app`，工作目录为项目根目录，无需添加 `opencv_cgo` 标签或 OpenCV 环境变量。现有配置如果填写了 `-tags opencv_cgo`，请移除该参数以使用内置后端；调试时保留 GoLand 默认编译参数。

内置库位于 `third_party/opencv/windows-amd64/bin/`，通过 `go:embed` 编入程序。运行时自动释放到当前用户缓存目录 `AutoGo/opencv/<内容摘要>/` 并加载；无需在 exe 旁附带 DLL，也无需在目标电脑安装 OpenCV。需要保留源码中的全部 DLL 文件，分发源码时也应包含它们。此方式运行时需要可写的用户缓存目录。

修改 `opencv_match_bridge.cpp` 或其头文件后，执行以下命令更新内置桥接 DLL（需要 MinGW g++，此命令不会生成应用 exe）：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_opencv_bridge_windows.ps1
```

Windows 手动选择 CGO 后端（可选，仍需单独配置运行时 DLL）：

```powershell
$opencvRoot = Resolve-Path ".\third_party\opencv\windows-amd64"
$env:PATH = "C:\msys64\ucrt64\bin;$opencvRoot\bin;$env:PATH"
$env:CGO_LDFLAGS = "-L$opencvRoot\lib"
go run -tags opencv_cgo .
```

macOS：

```bash
brew install opencv pkg-config
export CGO_CXXFLAGS="$(pkg-config --cflags opencv4)"
export CGO_LDFLAGS="$(pkg-config --libs opencv4)"
go run -tags opencv_cgo .
```

涉及设备截图、节点抓取和 App 信息查询的功能需要本机可用 `adb`，并已连接 Android 设备。

## 编译

### 本地普通构建

Windows amd64 普通构建会自动编入内置 OpenCV 后端和所需 DLL，直接 `go build` 即可。其他平台的普通构建不启用 OpenCV；macOS 可按上方方式使用 `opencv_cgo`。

Windows（带图标，启动不弹命令行窗口）：

```powershell
# 首次编译前安装资源生成工具
go install github.com/akavel/rsrc@latest

# 生成 Windows 图标/manifest 资源
rsrc -ico build/logo.ico -manifest windows_icon.manifest -arch amd64 -o rsrc_windows_amd64.syso

# 编译 GUI 子系统版本：-H windowsgui 用于隐藏命令行窗口
go build -ldflags="-s -w -H windowsgui" -o "build/AutoGo图色助手.exe" .

# 清理临时资源文件，图标已嵌入 exe
Remove-Item rsrc_windows_amd64.syso
```

macOS / Linux：

```bash
mkdir -p build
go build -ldflags="-s -w" -o "build/AutoGo图色助手" .
```

### 本地 OpenCV 单文件构建

OpenCV 单文件构建会启用 `opencv_cgo`，并最小静态编译 OpenCV `4.13.0`。首次执行会下载并编译 OpenCV，耗时较长；后续会复用默认工作目录缓存。生成的 Windows exe / macOS 可执行文件不需要额外放置 OpenCV DLL 或 dylib。

Windows amd64：

```powershell
# 需要 MSYS2 UCRT64 MinGW 工具链，确保 gcc/g++/mingw32-make 可用
$env:PATH = "C:\msys64\ucrt64\bin;$env:PATH"

powershell -ExecutionPolicy Bypass `
  -File ".\scripts\build_with_static_opencv_windows.ps1" `
  -Output "build\AutoGo图色助手-opencv.exe" `
  -BuildOpenCVIfMissing
```

macOS arm64 / amd64：

```bash
# 需要 Xcode Command Line Tools 和 cmake；如缺少 cmake 可先执行：brew install cmake
bash scripts/build_with_static_opencv_macos.sh \
  --output "build/AutoGo图色助手-opencv" \
  --arch "$(go env GOARCH)" \
  --build-opencv-if-missing \
  --ldflags "-s -w"
```

如需指定 macOS 架构，将 `--arch` 改为 `arm64` 或 `amd64`。

## 测试

```bash
go test ./...
```

## 备注

- 界面中显示为“待实现”的功能后续随缘更新。

- 本项目纯AI在原项目上进行编写代码，如有bug可让AI帮你修改
