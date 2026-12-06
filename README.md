# Cloudy Next

Cloudy 的非官方二次开发版，基于 [nya-owo/cloudy](https://github.com/nya-owo/cloudy) v1.4.6 修改，当前版本 **2.0.0**。

Cloudy 本体基于 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)，以 AGPL-3.0 开源。本项目同样遵循 AGPL-3.0。

> 本项目是非官方修改版，**与网易云音乐官方无关**。原作者：nya（[nya-owo/cloudy](https://github.com/nya-owo/cloudy)）。此项目由AI辅助制作。

---

## 相比 Cloudy 1.4.6 改了什么

### 品牌与发布

- 应用更名 **Cloudy Next**，版本号 1.4.6 → **2.0.0**
- 设置 › 关于 重写说明：标注原作者、上游仓库，并声明「与网易云音乐官方无关」
- 关于页按钮由「源码 / 原项目」两个，改为「源码 / 原作者 / 原项目」三个
- 数据目录标识符保持不变，升级不丢歌单、设置和登录态
- 发布产物按平台分架构打包，不再提供应用内更新所需的 `update-*.json` 与增量包

### 歌词

- **卡拉 OK 逐字填充**（设置里的「丝滑滚动」）：唱到哪填到哪，一道光扫过去；可按字母、按词，或整句一起出来；折行的句子两种填充都按字母走
- 修卡拉 OK 刚切到歌词页时掉帧
- **间奏三点动画**：超过 10 秒的间奏，静默半秒后，本该出词的位置浮现三个呼吸的点，下一句在下方滑入让位，歌声回来时收掉（对齐 Apple Music 的做法）
- 桌面歌词的**浅色胶囊填充**修正（浅色模式下高亮块不再是脏边）
- 桌面歌词**防录屏**：窗口按系统能力排除在录屏/截屏之外
- 歌词排版「滚动 / 透视」与回弹强度调节

### 视频导出

- **歌词视频导出**：把正在播放的歌词录成视频，支持高亮/滚动样式与帧率选择
- 导出时句与句之间**先停留再滑动**，不再一路滑到底
- 新增**桌面歌词样式导出**模式，可以按桌面歌词的样子出片

### 音质与音效

- 接入**高清臻音**与**杜比全景声**音质
- 音质菜单**过滤掉当前账号/歌曲不可用的档位**，并显示对应文件大小
- **移除网易云音效**（沉浸环绕声 / 音效方案整块下线）

### 评论

- 评论面板打开时，歌词不再继续高亮抢视线
- 修评论界面下歌词消失、悬停出空框的问题

### 设置

- 若干设置项改名，措辞与行为对齐
- 新增**律动开关**，可关掉频谱律动

### 移除

- 设置 › 关于 里的**「支持作者」**整块（赞助入口、收款码等）
- 「更新内容」窗口底部的**赞助入口**
- **应用内更新**：不再检查、下载、安装更新
- **网易云音效**方案

---

## 下载

见 [Releases](https://github.com/xiao-czi/cloudy/releases)。

| 平台 | 架构 | 文件 |
| --- | --- | --- |
| Windows | amd64 / arm64 | `Cloudy-Next-2.0.0-<arch>-windows-setup.exe` |
| Windows | amd64 / arm64 | `cloudy-next-2.0.0-windows-<arch>.tar.gz` |
| Linux | amd64 / arm64 | `Cloudy-Next-2.0.0-<arch>-linux.deb` |
| Linux | amd64 / arm64 | `cloudy-next-2.0.0-linux-<arch>.tar.gz` |
| macOS | amd64 / arm64 | `cloudy-next-2.0.0-darwin-<arch>.tar.gz` |

Linux 免 root 安装：`sh install.sh`。

macOS 的 `.dmg` 需要 macOS 环境打包，暂未提供，解开 tar.gz 后把 `Cloudy Next.app` 拖进「应用程序」即可。

## 构建

```sh
go build ./...
go tool mygo build -platform windows/amd64,windows/arm64,linux/amd64,linux/arm64,darwin/amd64,darwin/arm64
```

需要 Go 与 [mygo](https://github.com/nya-owo/mygo)；Windows 安装包依赖 NSIS，macOS 的 dmg 只能在 macOS 上打。

## 许可

AGPL-3.0，与上游一致。修改自 Cloudy（© nya），Cloudy 修改自 mygo-cloudmusic（© egoist）。
