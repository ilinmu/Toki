# 時 · Toki

A local-first photo library, built as a native desktop app in pure Go.
纯 Go 编写的本地优先照片库：原生界面、非破坏性编辑、照片不出本机。

[![CI](https://github.com/ilinmu/Toki/actions/workflows/ci.yml/badge.svg)](https://github.com/ilinmu/Toki/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ilinmu/Toki?display_name=tag)](https://github.com/ilinmu/Toki/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Homepage](https://img.shields.io/badge/homepage-ilinmu.github.io%2FToki-5b9bff)](https://ilinmu.github.io/Toki/)

当前版本：**v0.1.10** · [下载](https://github.com/ilinmu/Toki/releases/tag/v0.1.10) · [项目主页](https://ilinmu.github.io/Toki/)

![网格视图（浅色）](docs/screenshots/grid-light.png)

## 特性

- **照片墙**：网格按日期分组、瀑布流按最矮列；布局、侧栏计数按变更缓存，滚动时只构建可见卡片 / 胶片条，缩略图采用 Retina 清晰度（360 / 480 / 640px `CatmullRom` 重采样）并在后台加载，万级照片也能立刻打开。
- **查看器**：深色舞台、胶片条、滚轮（含高分辨率鼠标）以光标为中心缩放（10%–800%）、拖动平移、幻灯片；小于可视区域的原图以实际尺寸居中显示，不强行放大拉伸。
- **Finder 双击打开**：已注册 JPEG / PNG / GIF / BMP / WebP / TIFF 的扩展名与系统类型（UTI），把图片的「打开方式」设为 Toki 并「始终以此方式打开」后，同格式的照片都从这里打开。库外的照片以它所在的文件夹作为临时片夹：胶片条与左右键切换的是这个文件夹里的图片，不写入图库；只有收藏它，这一张才加入资料库。
- **整理**：星标、收藏、标签（右键可删除）、相册、按文件夹与年份浏览、组合搜索（文本 × 星级 × 来源 × 排序 × 筛选）。
- **移除文件夹**：右键文件夹即可从资料库移除；会先确认「不会删除本地文件」（可勾「以后不再提醒」关掉，也能在设置里打开），之后可以重新导入。已收藏的照片会留在资料库里，不会跟着文件夹消失。
- **非破坏性编辑**：裁剪（比例预设）、拉直、旋转翻转、曝光 / 对比度 / 饱和度 / 色温 / 暗角，逐张撤销重做。
  缩略图、预览与导出共用同一份渲染结果。
- **导出**：8 档尺寸、4 档质量、文件名加序号、水印。
- **元数据**：读 EXIF（相机、ISO、光圈、曝光、焦距、GPS、拍摄时间）；写 XMP（JPEG 内嵌，其它格式写边车）。
- **监视文件夹**：新照片自动出现；原文件永远只读；导入后在后台预生成缩略图与小预览，减少首次浏览的「载入中」。
- **格式**：JPEG、PNG、GIF（动画会播放）、BMP、WebP、TIFF。
- **应用内更新**：菜单「检查更新…」或在设置弹窗内直接内联检查签名发布的最新版本，阅读更新说明、点「立即更新」下载并校验签名，
  重启后运行新版本；设置里可以打开「自动检查更新（每 24 小时）」，发现新版本时标题栏出现提示。
- **连续过渡与无障碍**：胶囊滑动、卡片展开至查看器 / 详情、照片墙 FLIP 重排、侧栏滑入与控件锚定弹窗均采用快起慢收过渡，键盘操作进一步缩短时长；开启系统「减弱动态效果」时自动收敛为约 150ms 淡入淡出。
- **纯本地**：照片与资料库都不上传、无账号、无遥测；库保存在 `~/Library/Application Support/Toki/`
  （Linux 为 `~/.config/Toki/`）。唯一的联网是检查更新，默认关闭（见 [`docs/updates.md`](docs/updates.md)）。

## 下载

macOS、Linux、Windows 的安装包在 [Releases](https://github.com/ilinmu/Toki/releases)：

| 平台    | 产物                                      |
| ------- | ----------------------------------------- |
| macOS   | `toki-<版本>-universal.dmg`               |
| Linux   | `toki-<版本>-linux-<架构>.tar.gz`、`.deb` |
| Windows | `toki-setup-<版本>-<架构>.exe`            |

macOS 构建为 ad-hoc 签名（未公证），首次打开需要在「系统设置 › 隐私与安全性」里允许。

## 更新

「检查更新…」在「显示」菜单里，设置面板里也有同样的按钮和状态。检查只读发布页上的版本清单，不发送任何资料。
自动检查默认关闭；打开后每隔 24 小时查一次（启动时如果距上次超过 24 小时，也会查一次）。

- **手动更新**：面板显示新版本号与更新说明，「立即更新」下载（有增量包时只下变化的部分）、校验签名、
  在原位置替换应用；重启后生效。
- **自动检查**：发现新版本时在应用内打开同一个面板，标题栏同时留下「有新版本 x.y.z」的提示；
  「稍后」关掉面板不会丢，提示还在。
- **不能自更新的情况**：开发版、包管理器安装到只读目录（如 `/opt`）的版本。面板会说明原因，并给出去发布页的按钮。

升级是签名的：应用只接受用仓库私钥签出的更新。发布流程、密钥与平台差异见 [`docs/updates.md`](docs/updates.md)。
v0.1.6 之前的版本没有更新器，需要手动装一次。

## 从源码构建

需要 Go 1.27+；不需要 Node、cgo 或 Xcode（打包 dmg 需要 macOS）。

```sh
cd app
go tool mygo dev      # 开发模式
go test ./...         # 无窗口测试
go tool mygo build    # 打包到 build/
```

打发布包时把更新私钥交给 `mygo build`，才会同时产出签名更新与清单
（见 [`docs/updates.md`](docs/updates.md)）：

```sh
MYGO_UPDATER_PRIVATE_KEY="$(cat ~/Library/Application\ Support/mygo/update-keys/mygo-update.key)" \
  go tool mygo build
```

想用示例照片试：`TOKI_SEED="$PWD/testdata/demo-photos" go tool mygo dev`。

## 技术栈

| 层 | 选择 | 说明 |
| --- | --- | --- |
| 语言 | Go 1.27+ | 单二进制，`CGO_ENABLED=0`，没有 Electron / Node / 前端运行时 |
| UI 与窗口 | [MyGo 1.0](https://github.com/egoist/mygo) | 保留模式响应式原生控件（Signal / Memo / FrameLoop）、自绘标题栏、菜单、文件监视与全平台打包（`.app` / `.dmg` / `.deb` / `.exe`），纯 Go 无 cgo |
| 图像 | `image/jpeg` / `image/png` / `image/gif`，`golang.org/x/image/{bmp,webp,tiff}` | 解码、方向校正、面积平均缩放、编辑渲染；动画 GIF 按帧合成与播放 |
| 数据 | JSON + 原子 rename | `library.json`、`settings.json`，无数据库；缩略图为磁盘 JPEG + 内存 LRU |
| 元数据 | 自写 EXIF / XMP | 解析 JPEG APP1，写 XMP（JPEG 内嵌，其它格式 `.xmp` 边车） |
| 构建与发布 | GitHub Actions + `go tool mygo build` | 三平台测试、密钥扫描、CodeQL、打标签自动发布 Release（含签名更新与增量包） |
| 项目主页 | GitHub Pages | `docs/index.html`，单文件静态页 |
| 许可 | MIT | 见 [`LICENSE`](LICENSE) |

## 开发

```sh
make test    # go test ./...（在 app/）
make lint    # gofmt、go vet、mygo vet、staticcheck
make build   # 当前平台的安装包
```

更多内容：

- [`docs/architecture.md`](docs/architecture.md) — 模块、数据模型、缩略图、编辑与监视
- [`docs/updates.md`](docs/updates.md) — 应用内更新的行为、签名与发布流程
- [`docs/ui.md`](docs/ui.md) — 界面结构、Token 与交互约定，截图说明
- [`docs/decisions.md`](docs/decisions.md) — 工程取舍
- [`docs/todo.md`](docs/todo.md) — 明确推迟的功能
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — 提交流程与代码风格
- [`SECURITY.md`](SECURITY.md) — 安全问题怎么报

## 键盘

| 键           | 作用                               |
| ------------ | ---------------------------------- |
| ⌘K           | 聚焦搜索框（输入即筛选，Esc 清空） |
| ⌘⇧K          | 命令面板                           |
| ⇧⌘L          | 深色 / 浅色外观                    |
| ⇧⌘I          | 显示或隐藏照片信息                 |
| ⌘1 / ⌘2 | 网格 / 瀑布流                     |
| ⌘O / ⌘R / ⌘E | 导入文件夹 / 同步本地文件夹 / 导出 |
| ⇧⌘N          | 新建相册                           |
| ⌘A           | 全选                               |
| F            | 收藏当前照片                       |
| 1–5          | 查看器里打星                       |
| ← / → / Esc  | 查看器里切换 / 关闭                |

## 截图

两套外观都截图在同一份示例库上：浅色在前，深色在后。查看器的舞台在两种外观下都保持深色。

| 浅色                                   | 深色                                     |
| -------------------------------------- | ---------------------------------------- |
| ![网格](docs/screenshots/grid-light.png)   | ![网格（深色）](docs/screenshots/grid.png)   |
| ![瀑布流](docs/screenshots/masonry-light.png) | ![瀑布流（深色）](docs/screenshots/masonry.png) |
| ![单张查看](docs/screenshots/oneup-light.png) | ![单张查看（深色）](docs/screenshots/oneup.png) |
| ![编辑](docs/screenshots/edit-light.png)   | ![编辑（深色）](docs/screenshots/edit.png)   |
| ![命令面板](docs/screenshots/command-light.png) | ![命令面板（深色）](docs/screenshots/command.png) |
| ![时间轴](docs/screenshots/timeline-light.png) | ![时间轴（深色）](docs/screenshots/timeline.png) |

![查看器](docs/screenshots/lightbox.png)

更多在 [`docs/screenshots/`](docs/screenshots/)；截图由 `make preview` 两套外观各渲染一次（`TOKI_PREVIEW_THEME=light` 输出 `*-light.png`）。

## 许可

[MIT](LICENSE)。
