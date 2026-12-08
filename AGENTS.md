# AGENTS.md

## 项目与工作区约定

`kde-pixelorama-thumbnailer` 为 KDE Dolphin 生成 Pixelorama `.pxo` 项目的首帧缩略图，并让 Gwenview 打开同一帧。本工作区维护的 KDE 插件采用 `GPL-3.0-only`，并提供 Debian `.deb` 和 Arch `.pkg.tar.zst` 两种本机软件包。各插件独立维护和安装。上游 Pixelorama 源码采用其自身的 MIT 许可证。

Pixelorama 解码使用 Go 标准库。KIO 启动静态链接的命令行程序，Qt 6 应用通过 `QImageIOPlugin` 调用同一解码器。Go 运行时内嵌在产物中，构建和使用都无需 Godot 或 Pixelorama。

## 目录

```text
.
├── AGENTS.md
├── LICENSE
├── README.md
├── build.sh
├── go.mod
├── src/
│   ├── cmd/kde-pixelorama-thumbnailer/main.go
│   ├── pxo/
│   │   ├── decode.go
│   │   ├── decode_test.go
│   │   └── render.go
│   ├── qt-wrapper/
│   │   ├── CMakeLists.txt
│   │   ├── pxo_plugin.cpp
│   │   ├── pxo.json
│   │   └── bridge/                  # Go C ABI 和设备回调
│   └── packaging/
│       ├── arch/PKGBUILD
│       ├── kde-pixelorama-thumbnailer.xml
│       └── pixelorama.thumbnailer
└── bin/
    ├── raw/
    ├── deb/
    └── arch/
```

源码、测试和注册资源置于 `src/`，唯一构建入口是根目录的 `build.sh`。`bin/` 存放本地构建产物，已加入 `.gitignore`。

## 开发和打包依赖

| 目标 | 依赖 |
| --- | --- |
| 编译与 Go 测试 | Linux、Go 1.22+、Bash、GNU coreutils。Qt 插件使用 cgo、GCC、G++、GNU make、CMake 及 Qt 6 Core/Gui 开发文件。Go 模块只有标准库，可设置 `GOPROXY=off` 验证。 |
| Debian `.deb` | `golang-go`、`build-essential`、`cmake`、`qt6-base-dev`、`qt6-base-dev-tools`。另需 `dpkg`、`dpkg-dev`（含 `dpkg-shlibdeps`）和 `findutils`。 |
| Arch `.pkg.tar.zst` | `go`、`cmake`、`qt6-base`、`pacman`（含 `makepkg`）、`base-devel`（含 GCC、G++、make 和 fakeroot）、GNU tar、gzip。`makepkg` 也检查 `kio` 和 `shared-mime-info`。 |
| 桌面验证 | Dolphin、Gwenview、KIO 6.6+（Debian 名为 `kio6`，Arch 名为 `kio`）、`shared-mime-info` 和 Qt 6。隔离测试可使用 `dbus-run-session` 和 Qt offscreen 平台插件。 |

Go 版本以根目录 `go.mod` 为准。Linux 发行版的 Go 工具链较旧时，使用满足版本要求的工具链。新增开发依赖时同步更新 README。

## PXO 首帧解码

`src/pxo` 提供 `DecodeFirstFrame(r io.ReaderAt, size int64) (image.Image, error)`。ZIP 中央目录需要随机访问，因此接口接受 `io.ReaderAt` 和文件长度。`data.json` 给出画布尺寸、颜色模式、图层和时间轴。JSON 扫描会经过整个元数据，只将首帧反序列化为 Cel 数据。ZIP 成员名以 `/` 分隔，帧和图层成员的编号从 1 开始，`current_frame` 从 0 开始。可选 `mimetype` 成员接受 `application/x-pixelorama` 和历史值 `image/pxo`。

首帧按以下顺序获取。

1. `preview.png`。Pixelorama v1.1.6 起保存这个成员，内容是保存时选中的帧，最长边为 256 像素。仅当 `current_frame == 0`，或项目只有一帧且没有保存帧号时使用。损坏的 PNG 会触发后续路径。
2. `image_data/final_images/1`。项目启用保存合成图像时，通过画布尺寸读取这张原始 RGBA 图像，也适用于已合成的索引色项目。
3. `image_data/frames/1/layer_<n>`。读取普通 RGBA Cel，根据 `image_size`、`offset`、可见性、图层/Cel 透明度和 Z-index 进行裁切与 source-over 合成。穿透组控制子图层可见性，音频图层不参与绘制。顺序按 `layer_index + z_index`，相同值再按 `z_index` 排序。

复杂内容可使用 Pixelorama 自己生成的首帧合成结果。若没有这类结果，索引色图层、3D、tilemap、图层特效、非普通混合模式、非穿透组、剪贴蒙版或动画透明度会使缩略图生成失败。旧版非 ZIP 存档也会返回读取错误。打开这些文件时，Dolphin 会显示普通文件图标。

将 PXO 内容视为不可信输入。读取成员时校验 ZIP 的声明长度和 CRC，拒绝重名成员。`data.json` 上限 32 MiB，内嵌 PNG 上限 2 MiB 和 256×256 像素。原始画布或 Cel 上限为 16 Mi 像素且单边不超过 16,384 像素，图层合成还限制为 4,096 层与 128 MiB 原始像素数据。保持错误返回和裁切行为，避免为了构建缩略图解码后续帧。

## KDE 入口和安装文件

```text
kde-pixelorama-thumbnailer INPUT OUTPUT SIZE
```

- `INPUT` 是本地 PXO 文件，`OUTPUT` 是 KIO 分配的 PNG 输出路径，`SIZE` 是请求的最长边上限。
- CLI 保持宽高比。缩小使用最近邻，原始图像已经在上限内时直接编码。处理失败输出诊断并返回非零状态。
- `pixelorama.thumbnailer` 按 `Exec=/usr/bin/kde-pixelorama-thumbnailer %i %o %s` 注册命令。MIME 定义关联 `.pxo` 与 `application/x-pixelorama`，同时设置历史别名 `image/pxo`。
- 两种软件包均安装 `/usr/bin/kde-pixelorama-thumbnailer`、`/usr/share/thumbnailers/pixelorama.thumbnailer`、`/usr/share/mime/packages/kde-pixelorama-thumbnailer.xml` 和 Qt `imageformats/libqpxo.so`。许可证位于 Debian 的 `/usr/share/doc/kde-pixelorama-thumbnailer/copyright` 或 Arch 的 `/usr/share/licenses/kde-pixelorama-thumbnailer/`。
- MIME 数据库由发行版包管理器的钩子更新。Dolphin 管理预览启用状态和缓存。软件包的文件由包管理器安装和移除。
- 一切特权操作必须用户运行。

## Gwenview 与 Qt 6

`pxo.json` 注册 `pxo` 格式和 `application/x-pixelorama`。Gwenview 通过 Qt 支持的 MIME 类型识别文件，用 `QImageReader` 从 `QBuffer` 读取。Qt wrapper 也支持可随机访问的本地 `QFile`。自动探测先检查 ZIP 签名，再用 Go 判断归档是否属于 Pixelorama。探测和读取尺寸始终恢复设备位置。

`bridge/` 使用 `cgo -buildmode=c-archive` 把 Go 解码器链接到 `libqpxo.so`。Go 通过同步 `ReadAt` 回调读取 ZIP 的指定区间，解码后复制像素到 Qt 分配的 `QImage::Format_RGBA8888`。C++ 和 Go 都只在同步调用中借用对方的缓冲区。Qt handler 缓存解码结果，让同一个 `QImageReader` 的尺寸查询和读取共享一张图像。原生插件保持映射到进程退出，以配合内嵌 Go 运行时。

插件只读并显示首帧，分辨率取决于解码器选中的首帧数据。若读取的是 `preview.png`，最长边为 256 像素。Qt 插件路径由发行版的 `qtpaths6` 查询。在目标发行版构建，打包时声明相应的 Qt 运行时和 minor 版本下限。

## 构建与验证

| 命令 | 产物 |
| --- | --- |
| `./build.sh` 或 `./build.sh raw` | `bin/raw/kde-pixelorama-thumbnailer` 和 `bin/raw/imageformats/libqpxo.so` |
| `./build.sh deb --version X.Y.Z` | `bin/deb/kde-pixelorama-thumbnailer_X.Y.Z_<arch>.deb` |
| `./build.sh arch --version X.Y.Z` | `bin/arch/kde-pixelorama-thumbnailer-X.Y.Z-1-x86_64.pkg.tar.zst`，使用 Arch 默认压缩格式 |

打包版本按显式参数、`RELEASE_TAG`、当前提交上的 Git 标签依次取值。缺少版本时在终端提示输入，非交互环境直接报错。接受 `X.Y.Z` 或 `vX.Y.Z`，数字分量不可有前导零，包内版本省略 `v`。`raw` 构建无需版本。旧式 `./build.sh deb X.Y.Z` 和 `./build.sh arch X.Y.Z` 仍可使用。

在发行版原生环境或容器中构建各自的软件包。Debian 用 `dpkg-deb --root-owner-group` 组装包并提供校验和。Arch 构建脚本生成临时源码归档和 SHA-256 校验值，`PKGBUILD` 通过 `./build.sh raw` 编译，在 `package()` 中把文件装入包目录。以普通用户执行 `makepkg`。

- `CGO_ENABLED=0 GOPROXY=off go test ./src/pxo` 检查首帧选择、合成顺序、透明度和损坏文件。
- 修改打包流程后，使用 `dpkg-deb -c` 或 `pacman -Qlp` 检查包名、版本、注册文件和许可证。隔离验证使用临时目录和独立的 XDG 设置。
- 使用上游 3D 图层、动画图层效果和 tilemap 样本验证内嵌预览路径。回归动画首帧时使用首帧与保存时选中帧不同的样本，并直接比较输出像素。
- 修改 Qt wrapper 后，用 `QT_PLUGIN_PATH="$PWD/bin/raw"` 运行 `QImageReader` 或 Gwenview 测试已知 `.pxo` 文件，覆盖自动探测、尺寸、透明度和首帧图像。

## GitHub Release

`.github/workflows/release.yml` 监听远端 `vX.Y.Z` 或 `X.Y.Z` 标签。Debian 13 和 Arch Linux 的 x86-64 容器分别安装构建依赖，以普通用户执行离线 Go 测试，并使用 `--version` 传入当前标签。各任务验证软件包内的版本、CLI、Qt 插件和注册资源。GitHub runner 还用 `git archive` 从对应提交生成源码附件，项目没有需要额外归档的第三方 Go 模块。

两个任务均成功后，发布任务才会创建 GitHub Release，附上 `.deb`、`.pkg.tar.zst` 和 `kde-pixelorama-thumbnailer-source.tar.gz`。仅发布任务有 `contents: write` 权限。

## 上游参考

- [Pixelorama v1.2.4 的保存和读取逻辑](https://github.com/Orama-Interactive/Pixelorama/blob/v1.2.4/src/Autoload/OpenSave.gd)
- [Pixelorama v1.2.4 的项目和 Cel 数据](https://github.com/Orama-Interactive/Pixelorama/blob/v1.2.4/src/Classes/Project.gd)
- [上游示例 PXO](https://github.com/Orama-Interactive/Pixelorama/tree/v1.2.4/Misc/example_pxo_files)
- [KIO 标准缩略图入口](https://github.com/KDE/kio/commit/6ceb450a84684c28097c7aa046bdfa2df80824b6)
