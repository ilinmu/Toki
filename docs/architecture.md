# 架构

Toki 是一个纯 Go 的单二进制应用：MyGo 原生 UI，无前端运行时、无 cgo，代码在 `app/`。

## 目录

```
app/
├── app.go             app 状态、视图骨架、工具栏/侧栏/状态栏、偏好读写、main()
├── model.go           Photo / Album / EditState / Library（JSON 库、原子保存、互斥）
├── library_index.go   库的派生索引：排序快照、按路径查找、侧栏计数（按变更重建）
├── openfile.go        从 Finder / 文件管理器打开图片，库外照片以所在文件夹为临时片夹浏览
├── scan.go            目录遍历、增量判断、内容指纹去重、清理失效项
├── exif.go            EXIF 解析（TIFF IFD/GPS）+ XMP 写入（JPEG 内嵌 / 边车）
├── imageops.go        解码（JPEG/PNG/GIF/BMP/WebP/TIFF）、方向校正、缩放（面积平均）、
│                      旋转/翻转/拉直/裁剪、JPEG 写出（透明铺白）、水印、指纹
├── anim.go            动画 GIF：合成帧、按延时播放、长动画跳帧限内存
├── confetti.go        收藏时的彩纸：自绘粒子、弹道与淡出
├── motion.go          连续性过渡底座：共享选中胶囊、卡片展开/退回、FLIP 重排、锚定弹窗与 ReduceMotion
├── spring.go          质量-弹簧-阻尼步进（缩略图尺寸与查看器缩放）
├── thumbs.go          缩略图：磁盘缓存 + 内存 LRU（GPU 位图）+ 后台工作池
├── actions.go         菜单、导入/刷新、星标、移出库、写元数据、全屏、文件监视、Finder 定位
├── export.go          导出管线与命名
├── update.go          更新策略：检查的时机与间隔、阶段、下载与重启（界面在 ui_update.go）
├── dialogs.go         导出 / 设置 / 相册 / 标签 / 更新 五个模态
├── ui_*.go            标题栏、侧栏、照片墙、检查器、查看器、更新面板、控件与主题
├── *_test.go          单元测试 + 视图测试 + 连续过渡测试（motion_test.go）+ 截图渲染
├── mygo.json                应用标识、版本、全平台图标与打包配置
└── resources/icon.{png,ico} 跨平台应用图标（1024px PNG 用于 macOS/Linux/Web，多尺寸 ICO 用于 Windows）
```

## 数据模型

```go
Photo{Path,Name,Root,Size,ModUnix,TakenUnix,Width,Height,Orientation,
      Stars,Caption,Tags,Albums,Edit,Undo,Redo,
      Make,Model,ISO,FNumber,ExposureTime,FocalLength,HasGPS,Lat,Lon}

EditState{Rotate,FlipH,FlipV,Angle,
          HasCrop,CropX,CropY,CropW,CropH}   // 归一化裁剪矩形 + 拉直角度

Album{ID,Name,Starred,Created}
Library{Folders,Photos,Albums,Tags,Prints}   // Prints: 指纹 → 路径，用于去重
```

- **持久化**：`library.json` 整体序列化，写入用「临时文件 + rename」保证原子性；`settings.json` 独立。
  单用户桌面库（万级照片）足够；换 SQLite 是后续可选升级（见 `decisions.md`）。
- **并发**：`Library.mu` 保护所有读写；扫描/导出/元数据写入在工作协程，结果通过
  `mygo.RunOnMain` 更新响应式 `ui.Signal`（`libRev`、`thumbRev` 等）驱动局部重绘。
- **派生数据**：`libraryData` 按原子 revision 缓存排序快照与侧栏计数；`flowModel` 按照片/宽度/排列缓存
  布局，并用按 y 排序的索引做二分查找；胶片条与侧栏都只构建可见部分。一帧的复杂度与照片总数无关。
- **原文件只读**：编辑、星级、标签都只存库里；「移出库」不改磁盘文件。

## 缩略图

1. 键 = `sha1(v2 + 路径 + mtime + 请求尺寸 + 编辑 JSON)`，所以**编辑一改或采样规格升级，缩略图自动失效重生**。
2. 命中内存 LRU（上限 400 张，超出 `ReleasePixels` 释放 CPU 像素）→ 直接返回；同时通过 `LatestBitmap` 按编辑状态索引，优先复用更高或同等分辨率的已有位图。
3. 否则读磁盘 `thumbs/<key>.jpg`，`ui.DecodeBitmap` 后入 LRU。
4. 都没有：投递到后台工作协程（队列 512，满了就放弃本次，下一帧再要；FLIP 重排期间通过 `deferQueue` 推迟非紧急入队）。
   磁盘上已有的缩略图只由协程读取、在主线程解码；缺失的才做 `解码 → 方向校正 → 应用编辑 → 按短边兜底（thumbFitSize）CatmullRom 高质量缩放 → 写 JPEG（质量 88）`。
   主线程从不做文件 I/O 或 JPEG 解码，滚动不会因为缩略图而停顿。
6. 导入或启动后，后台按 `360 / 480 / 640px` 三档网格尺寸与 `800px` 预览预生成缩略图（已在磁盘的跳过），
   用户首次浏览时不再逐张等待。
5. 网格只构建可见单元格，所以 1 万张照片与 10 张的首帧开销相同。

## 动画 GIF

`anim.go` 用 `gif.DecodeAll` 合成每一帧（含 disposal），按每帧延时播放；为限制内存，
帧数上限 120、总像素约 40 MP、边长上限 1200，超出的长动画按步长跳帧并合并延时。

## 渲染、过渡与编辑

- **连续过渡（`motion.go`）**：选中胶囊滑动（`pillTrack`）、卡片 ↔ 查看器 / 单张详情展开退回（`heroTransition`）、可见照片墙 FLIP 重排（`flowReflowState`，窗口 resize 与断点折叠静态豁免）、侧栏与控件锚定弹窗均由 `ui.FrameLoop` 驱动并在开启 `Preferences.ReduceMotion` 时自动退化为约 150ms 淡入淡出。
- **查看器尺寸与缩放**：`lightboxFit` 将自适应倍率上限钳制在 `1`，小于可视区域的原图按实际尺寸显示；`effectivePhotoSize` 结合 EXIF 方向与编辑状态计算占位尺寸，滚轮与按钮缩放通过质量-弹簧-阻尼（`spring.go`）追赶目标，拖动会停在当前画面。

`renderEdit(img, st)` 顺序固定：**旋转 90° 步进 → 水平/垂直翻转 → 拉直（双线性，扩边）→ 裁剪（归一化矩形）**。
编辑面板把改动写在草稿（`app.draft`）上，预览键用草稿，「应用」才落地成一个可撤销步骤。

## 从文件管理器打开

双击图片（或把图片拖到 Dock 图标、作为命令行参数）走 `OpenFiles` → `showOpenedFile`：

- **已经在库里**：照常进查看器，胶片条与左右键走库里的照片。
- **不在库里**：以图片所在文件夹（只读这一层目录，不递归）作为临时片夹，
  胶片条与左右键切换该文件夹里的图片。这一步**不写入图库**，也不登记文件夹。
- **收藏、打星、导出、编辑**这些只在库里成立的动作用到库外照片时，`keepInLibrary`
  把**这一张**加入资料库（`Root` 记它的文件夹，`Prints` 记指纹）；不会顺带导入整个文件夹。
- 关闭查看器时临时片夹被丢弃，除非这张照片已经因为收藏等原因进了资料库。

## 收藏与文件夹的生命周期

- **收藏 = 留在资料库**。`Library.RemoveFolder` 移除受监视的文件夹时，`Root` 在该目录下的照片
  只删非收藏的那些；收藏的照片留在库里（`lib.Folders` 里已经没有这个文件夹），
  所以「收藏」不会因为移除文件夹而清空。
- 重新导入同一个文件夹时按路径 `Upsert`，已有的星级、标签、收藏、编辑都保留。

## 监视

每个受监视文件夹一个 `mygo.WatchFiles`（递归、600 ms 去抖、忽略点目录与系统目录）。
收到图片类事件后**只重扫该文件夹**（增量判断，未变文件直接跳过），并通过 `pruneIn` 清理本地已删除或不可达的文件记录；启动刷新与同步按钮（`⌘R`）同样执行清理并刷新视图、给出状态提示。

## 元数据

- 读：解析 JPEG 的 APP1 段（`II`/`MM` TIFF、IFD0 → ExifIFD → GPS IFD），不引入完整 EXIF 库。
- 写：构造最小 XMP 包（`dc:title` / `dc:subject` / `xmp:Rating`），若已有
  `http://ns.adobe.com/xap/1.0/` 段则原地替换，否则插在 SOI 之后；重写文件用临时文件 + rename。
  非 JPEG 写 `<同名>.xmp` 边车。

## 更新

应用自己更新，但只接受签名的发布：`mygo.Updater` 按编译进二进制的地址读 `update-<平台>.json`，
比较版本后下载整包或增量包，用内置的 Ed25519 公钥校验签名，再在原位置替换应用（macOS 在应用退出后替换 `.app`，
Dock 保持同一个图标）。签名与发布由 `go tool mygo build` 完成，私钥只在 CI secret 里。

`app/update.go` 只保留策略与状态，界面（`ui_update.go`）按阶段绘制：

| 阶段 | 面板 |
| --- | --- |
| `updateChecking` | 转圈 + 「正在检查更新…」 |
| `updateLatest` | 「已是最新版本」与上次检查时间 |
| `updateFound` | 版本号、更新说明（`CHANGELOG.md` 的对应段落）、立即更新 / 稍后 |
| `updateDownloading` | 进度条与百分比 |
| `updateInstalled` | 「重启后运行新版本」+ 立即重启 |
| `updateFailed` | 原因与重试（下载失败时重下，不重查） |
| `updateUnavailable` | 开发版或只读安装位置，给出去发布页的按钮 |

- **时机**：偏好 `auto_check_update` 默认关闭；打开后启动时若距上次检查超过 24 小时就查一次，
  之后用 `time.AfterFunc` 按剩余间隔排下一次。手动检查不看间隔。
- **线程**：检查与下载在 goroutine 里，结果与进度回到主线程（`a.dispatch`，应用里是 `mygo.RunOnMain`，
  测试里直接调用），所以面板的所有输入都能在无窗口测试里构造。
- **提示**：发现新版本时自动打开面板（如果别的对话框正开着，就只留标题栏的提示与状态栏一行）；
  关掉面板后标题栏的「有新版本 x.y.z」仍在，直到安装或重启。

细节与发布步骤见 [`updates.md`](updates.md)。

## 测试

`go test ./...` 覆盖：扫描/增量/去重/清理、库往返、相册/标签/筛选、EXIF 解析（合成 TIFF）、
XMP 写入与替换、旋转/翻转/裁剪/拉直/缩放、导出（尺寸档位、应用的编辑）、撤销重做、
文件监视（真实文件系统事件）、网格/瀑布流及查看器等视图的无窗口渲染（`ui.NewTester`）+ 文案断言，
以及连续过渡、FLIP 缩放重排、内联检查更新、文件夹清理同步与 `ReduceMotion` / 无障碍验收（`motion_test.go`）。

`TestPreview` 是手工工具：把真实库渲染成 PNG 便于目视检查（`TOKI_PREVIEW_DATA` / `TOKI_PREVIEW_OUT`）。

性能回归在 `performance_test.go`：5000 张照片的网格 / 时间轴 / 胶片条只应构建可见元素，侧栏索引只应重建一次。
