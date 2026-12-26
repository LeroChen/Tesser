<p align="center">
  <img src="tesser.png" width="88" height="88" alt="">
</p>
<h1 align="center">Tesser</h1>
<p align="center"><strong>在 Windows 上，用独立窗口控制每一台 Mac。</strong></p>
<p align="center">
  <a href="https://github.com/LeroChen/Tesser/actions/workflows/windows.yml"><img alt="Windows 构建与测试" src="https://github.com/LeroChen/Tesser/actions/workflows/windows.yml/badge.svg?branch=main"></a>
  <a href="CHANGELOG.md"><img alt="版本" src="https://img.shields.io/badge/version-0.0.3-2563eb"></a>
  <a href="go.mod"><img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-087990?logo=go&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="许可证 GPL" src="https://img.shields.io/badge/license-GPL-6255ae"></a>
</p>
<p align="center">
  <a href="README.en.md">English</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="docs/usage.md">使用指南</a> ·
  <a href="docs/architecture.md">架构</a> ·
  <a href="CONTRIBUTING.md">参与开发</a>
</p>

Tesser 是一款 Windows x64 客户端，直接连接 macOS 自带的高性能屏幕共享。把常用的 Mac 固定到「开始」，下次点击就能打开远程桌面。Mac 端无需安装额外软件。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/devices-dark.png">
  <img alt="Tesser 设备库，示例 Mac mini 已连接，另外两台 Mac 可随时打开" src="docs/images/devices.png" width="100%">
</picture>

## 从设备库到桌面

| 想做什么 | 在 Tesser 里怎么做 |
| --- | --- |
| 同时使用多台 Mac | 每台 Mac 独立成窗。再次打开同一个地址和端口会切回原窗口，关闭设备库也能继续工作。 |
| 保持桌面布局 | 选择「原始分辨率」或固定为 1080p、1440p、4K。拖动窗口时只缩放画面。 |
| 让 Mac 适应窗口 | 选择「跟随窗口」。松开窗口边框后，Tesser 会请求新的虚拟屏幕尺寸。 |
| 跨系统复制 | 用控制栏「剪贴板」菜单或专用快捷键传递纯文本、HTML、PNG、文件和文件夹。也可以把文件直接拖进远程窗口。 |
| 播放声音、查看性能 | 安装时联网获取 AAC 音频组件。在控制栏的「显示」中打开性能信息，查看帧率、解码格式和音频状态。 |

## 快速开始

**先确认设备。** 建议使用 Windows 11 x64 和运行 macOS Sonoma 14 或更高版本的 Apple 芯片 Mac。Windows 使用 Media Foundation 解码，可能需要 HEVC 视频扩展。建议两端接入同一可信有线网络，确认控制连接及音视频 UDP 流量可达。参见 [Apple 高性能屏幕共享要求](https://support.apple.com/guide/mac-help/mchl1883115d/mac)。

### 1. 在 Mac 上开启屏幕共享

打开「系统设置 → 通用 → 共享 → 屏幕共享」，允许用于连接的账户访问。记下 Mac 的主机名或 IP 地址和账户短名称。高性能会话期间，Mac 的实体显示器可能会熄屏。

### 2. 在 Windows 上安装

从[官方发布页](https://github.com/LeroChen/Tesser/releases/latest)下载名称以 `Tesser-Setup-` 开头的 x64 安装程序。在 PowerShell 中用 `Get-FileHash` 计算文件的 SHA-256，与同页的 `SHA256SUMS.txt` 核对。安装完成后从开始菜单打开 Tesser。

安装器从 MSYS2 获取可选音频组件，校验压缩包和 DLL。离线时可取消重试，稍后联网重新运行安装程序补装音频。卸载可用「设置 → 应用 → 已安装的应用」。

<details>
<summary>开发者从源码构建</summary>

准备好 [Git](https://git-scm.com/)、[Go](https://go.dev/dl/) 1.27.3 或兼容的更新版本，以及 [PowerShell](https://github.com/PowerShell/PowerShell/releases) 7.4 或更新版本。在 PowerShell 里运行以下命令。

```powershell
git clone https://github.com/LeroChen/Tesser.git
Set-Location Tesser
./scripts/check.ps1 -WithAudio
./build/windows-amd64/Tesser.exe
```

脚本会验证依赖、运行测试并构建应用。带声音的版本需保留程序旁的音频 DLL 及声明文件。首次从干净源码构建时，可以省略 `-WithAudio` 跳过可选音频库下载。详见[离线准备与测试](docs/testing.md)。

</details>

### 3. 连接并创建快捷方式

在「添加 Mac」中填入地址，核对目标后输入 Mac 账户和密码。勾选「记住密码」后，成功登录的凭据会保存在 Windows 凭据管理器中。

在设备卡片上点「… → 添加到开始菜单」。点击提示中的「定位」，右键快捷方式选择「固定到开始」。下次从该图标启动时，Tesser 会直接打开对应的会话窗口。

## 控制栏与键盘

把鼠标移到窗口顶边中央即可展开控制栏。点击图钉让它常驻，或移开鼠标自动收起。

![会话控制栏，包含全屏、显示、剪贴板和窗口操作](docs/images/acrylic.png)

| 操作 | Windows 键盘 |
| --- | --- |
| 切换全屏 | <kbd>F11</kbd> 或 <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>Enter</kbd> |
| 展开或收起控制栏 | <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>M</kbd> |
| 在 Mac 窗口复制、剪切、粘贴 | <kbd>Win</kbd> + <kbd>C</kbd> / <kbd>X</kbd> / <kbd>V</kbd>，对应 Mac 的 Command 组合键 |
| 在 Windows 复制、剪切、粘贴 | <kbd>Ctrl</kbd> + <kbd>C</kbd> / <kbd>X</kbd> / <kbd>V</kbd> |
| 从 Mac 复制到 Windows | 在 Mac 窗口按 <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>C</kbd>，到 Windows 按 <kbd>Ctrl</kbd> + <kbd>V</kbd> |
| 从 Windows 粘贴到 Mac | 在 Windows 复制，到 Mac 窗口按 <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>V</kbd> |
| 向终端发送 Control+C | <kbd>Ctrl</kbd> + <kbd>C</kbd> |
| 搜索设备、添加 Mac | <kbd>Ctrl</kbd> + <kbd>F</kbd>、<kbd>Ctrl</kbd> + <kbd>N</kbd> |

以上为默认键位。进入「设置 → 键盘与快捷键」，可以为 Command、Option 和 Control 分配 Win、Alt 或 Ctrl，并预览当前的粘贴快捷键。更改适用于所有 Mac 会话。同一页的「跨设备快捷键」可选 Ctrl+Alt、Ctrl+Shift、Ctrl+Alt+Shift 或「仅用菜单」，复制和粘贴成对切换。

<details>
<summary><strong>查看显示、输入和剪贴板设置</strong></summary>

「设置」为新连接提供默认值。在连接页调整分辨率或全屏时，只会记住这台 Mac 的选择。点击「恢复默认设置」可重新跟随全局设置。会话控制栏里的更改仅影响当前窗口。下图和设备库截图由界面测试使用模拟数据生成。

![Tesser 设置，包括分辨率、滚轮速度、自动同步文本和图片以及 键盘与快捷键](docs/images/settings.png)

![为 Command、Option 和 Control 选择 Windows 键位](docs/images/keyboard.png)

</details>

## 常见问题

**从 Windows 粘贴的文件在哪里？** 文件会复制到登录账户的「下载」目录，保留文件夹结构。文件传输不会删除源文件。

**复制会自动传到另一台电脑吗？** 默认同步文本、富文本和图片。用 Mac 快捷键复制会更新 Windows 剪贴板，按 Mac 粘贴快捷键时才读取 Windows 新复制的内容。可在「剪贴板」菜单关闭。复制文件到 Windows 时，在 Finder 选中后按 Ctrl+Alt+C，保持选中直到提示「可在 Windows 粘贴」。详见[文件传输](docs/usage.md#文件传输)。

**能连接普通 VNC 或 Windows 远程桌面吗？** Tesser 仅支持 Mac 高性能屏幕共享。当前最高请求 3840 × 2160，实际帧率受 Mac、网络和 Windows 解码能力影响。

**会自动更新吗？** 安装版默认检查 GitHub 稳定版，验证更新包签名后安装，下次启动生效。可在设置里关闭自动更新或手动检查。初版源码标签没有配置更新渠道。见[发布说明](docs/release.md)。

## 参与项目

- **反馈问题**　先查阅[使用指南](docs/usage.md)，再[提交可复现的问题](https://github.com/LeroChen/Tesser/issues/new/choose)。请遮盖地址、用户名和剪贴板内容。安全问题请按[私下报告流程](SECURITY.md)处理。
- **提交代码**　阅读[贡献指南](CONTRIBUTING.md)、[行为准则](CODE_OF_CONDUCT.md)和[架构说明](docs/architecture.md)。可以用本地模拟服务测试大部分功能。
- **了解版本**　查看[变更记录](CHANGELOG.md)和[版本列表](https://github.com/LeroChen/Tesser/releases)。

Tesser 使用 [Go](https://go.dev/) 和 [MyGo](https://github.com/egoist/mygo) 构建。项目采用 [GNU GPL](LICENSE)，各文件的许可声明及第三方来源见[第三方说明](README.third-party.md)。
