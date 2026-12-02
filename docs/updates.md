# 更新

Toki 自己更新：菜单「检查更新…」问一次签名发布的最新版本，把说明、版本号与「立即更新」按钮放进应用内的面板；
下载完成后在原位置替换应用，重启即运行新版本。设置里可以打开「自动检查更新（每 24 小时）」，默认关闭。

## 它怎么工作

`app/update.go` 只保留策略：什么时候查、查到什么、面板显示哪一步。真正下载与替换由 MyGo 的签名更新器完成
（`mygo.Updater`，见 [MyGo 的更新文档](https://github.com/egoist/mygo/blob/main/docs/updates.md)）：

1. **查**：按编译进应用的地址读 `update-<平台>.json`，比较版本号；不比当前新就什么也不做。
2. **下**：新的版本有增量补丁（delta）时只下补丁，否则下整包；两种都按应用内置的公钥校验 Ed25519 签名。
3. **换**：macOS 上先把新 `.app` 放到旁边，等应用退出后由系统脚本替换，Dock 保持同一个图标；
   Linux 与 Windows 替换安装目录里的文件。重启后运行新版本，资料库、设置与缩略图都在原处。

面板按阶段显示：正在检查、已是最新、发现新版本（版本号 + 更新说明 + 立即更新 / 稍后）、下载中（进度条）、
已就绪（立即重启）。下载失败保留「重试」，失败的那次下载不会重新查一遍。

发现新版本时，标题栏右侧出现「有新版本 x.y.z」的提示；关掉面板后它还在这里，点一下重新打开。
自动检查默认关闭：这是一款本地优先的应用，照片与资料库都不上传，检查更新是唯一的联网动作。

## 发布

更新文件由 `go tool mygo build` 连同安装包一起产出，用 Ed25519 私钥签名：

```sh
# 一次性：生成密钥对（默认写到 ~/Library/Application Support/mygo/update-keys）
cd app && go tool mygo keygen
# mygo-update.pub 的内容已经写进 mygo.json 的 updates.publicKey

# 每次发布：给出私钥，才会签名并写出清单
MYGO_UPDATER_PRIVATE_KEY="$(cat ~/Library/Application\ Support/mygo/update-keys/mygo-update.key)" \
  go tool mygo build -platform darwin/universal -sign - -skip-notarize
```

每个平台除了安装包，还会得到：

| 文件 | 作用 |
| --- | --- |
| `toki-<版本>-<平台>.tar.gz` | 更新安装的应用本体（也是 Linux 的安装包） |
| `toki-<旧版本>-to-<版本>-<平台>.delta` | 只含变化部分的增量包 |
| `update-<平台>.json` | 清单：版本、说明（来自 `CHANGELOG.md` 的 `## <版本>` 段）、大小与签名 |

清单必须与安装包一起出现在 Release 的资产里（`releases/latest/download/` 是应用的检查地址）。
`.github/workflows/build.yml` 已经在打标签时：

1. 检查 `MYGO_UPDATER_PRIVATE_KEY` secret 是否存在（不存在的发布会让已安装的应用永远升不上来，所以直接失败）；
2. 把私钥交给 `go tool mygo build`；
3. 把 `.dmg` / `.exe` / `.tar.gz` / `update-*.json` / `*.delta` 一起放进草稿 Release。

私钥只放在 CI secret 与密码管理器里，不进仓库：能装上更新的人只有拿得到它的人，丢了它，
已安装的应用就再也收不到更新（只能手动装一次）。换密钥等于换公钥，同样要用户手动装一次。

版本号、`CHANGELOG.md` 的对应段落都必须先写好：签名的构建会读 `## <版本>` 这一节作为更新说明，读不到就报错。

## 平台

- **macOS**：应用要在能写入的位置，例如 `/Applications`（管理员）或 `~/Applications`。磁盘映像里的应用可以更新；
  开发版（`go tool mygo dev`）不能，面板会说明并给出去发布页的按钮。
- **Windows**：安装包按用户安装在 `%LOCALAPPDATA%\Programs`，就地更新。
- **Linux**：`install.sh` 装到 `~/.local/toki.app` 时可以自更新；`.deb`、`pacman` 等包管理器装的版本由包管理器升级，
  应用会说明「这个构建不能自动更新」。

## 首次上线

v0.1.6 之前的版本没有更新器：已经安装的 v0.1.5 及更早版本要手动装一次 v0.1.6，
之后的版本才能在应用内升级（含增量）。

## 测试

检查与下载在后台线程，所有落到界面的结果都收在 `app/update.go` 的阶段里，
测试给应用一个脚本化的 `updateEngine`（`app/update_test.go`），不需要网络、签名或窗口事件循环：

```sh
cd app && go test -run 'Update|Interval|Installing|TitleBar' ./...
```
