# kde-pixelorama-thumbnailer

为 KDE Dolphin 生成 Pixelorama `.pxo` 项目的首帧缩略图，并让 Gwenview 等 Qt 6 应用打开这些文件。Go 标准库负责解码，Qt 插件使用薄 C++ 适配层。运行环境需要 KIO 6.6+、`shared-mime-info`、Qt 6 和 C/C++ 运行库。无需安装 Pixelorama 或 Godot。

优先使用文件中保存的首帧预览或合成图，也能从普通 RGBA 图层合成首帧。若复杂图层缺少现成的首帧图像，Dolphin 会显示普通项目图标。

## 构建

- 通用开发依赖包括 Linux、Go 1.22+、Bash、GNU coreutils、GCC/G++、GNU make、CMake 和 Qt 6 Core/Gui 开发文件。
- Debian 打包需要 `dpkg`、`dpkg-dev` 和 `findutils`。Qt 开发包为 `qt6-base-dev`、`qt6-base-dev-tools`，编译器和 make 由 `build-essential` 提供。
- Arch 构建需要 `base-devel`、`go`、`cmake`、`qt6-base`。打包还需要 `pacman`（含 `makepkg`）、GNU tar 和 gzip，以及已安装的 `kio` 和 `shared-mime-info`。

```sh
./build.sh raw          # bin/raw/ 中的 CLI 和 Qt 插件
./build.sh deb --version 0.1.1    # bin/deb/*.deb，在 Debian 系环境构建
./build.sh arch --version 0.1.1   # bin/arch/*.pkg.tar.zst，在 Arch x86_64 环境构建
CGO_ENABLED=0 go test ./src/pxo
```

省略 `--version` 时，脚本依次读取 `RELEASE_TAG`、当前提交上的 Git 标签，或在终端提示输入。软件包版本会去掉标签开头的 `v`。

## 安装

将下列路径换成实际包名，用对应的包管理器安装。

```sh
sudo apt install ./package.deb
sudo pacman -U ./package.pkg.tar.zst
```

重新打开 Dolphin，在「配置 Dolphin → 界面 → 预览」中启用 **Pixelorama 项目**。重新打开 Gwenview 后，可用「文件 → 打开」浏览 `.pxo` 首帧。卸载用 `sudo apt purge kde-pixelorama-thumbnailer` 或 `sudo pacman -R kde-pixelorama-thumbnailer`。

## 发布

推送 `vX.Y.Z` 或 `X.Y.Z` 标签后，GitHub Actions 会在 Debian 13 和 Arch Linux 环境检查并构建 x86-64 软件包。两边通过后，GitHub Release 会附上 `.deb`、`.pkg.tar.zst` 和对应源码归档。

项目按 [GNU GPL 第 3 版](LICENSE)（`GPL-3.0-only`）发布。开发细节见 [AGENTS.md](AGENTS.md)。
