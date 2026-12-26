<p align="center">
  <img src="tesser.png" width="88" height="88" alt="">
</p>
<h1 align="center">Tesser</h1>
<p align="center"><strong>One Windows desktop. A window for each Mac.</strong></p>
<p align="center">
  <a href="https://github.com/LeroChen/Tesser/actions/workflows/windows.yml"><img alt="Windows build and tests" src="https://github.com/LeroChen/Tesser/actions/workflows/windows.yml/badge.svg?branch=main"></a>
  <a href="CHANGELOG.md"><img alt="Version" src="https://img.shields.io/badge/version-0.0.3-2563eb"></a>
  <a href="go.mod"><img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-087990?logo=go&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="GPL license" src="https://img.shields.io/badge/license-GPL-6255ae"></a>
</p>
<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="#build-and-connect">Quick start</a> ·
  <a href="docs/architecture.md">Architecture</a> ·
  <a href="SECURITY.md">Security</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

Tesser connects a Windows x64 PC to the high-performance screen sharing service built into macOS. Pin a Mac to Start and open its desktop directly. Nothing extra needs to run on the Mac. The current interface is in Simplified Chinese.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/devices-dark.png">
  <img alt="Tesser showing a connected Mac mini and two other sample Macs" src="docs/images/devices.png" width="100%">
</picture>

## What you can do

- **Work across Macs.** Open multiple sessions, switch back to an existing window and close the device library without disconnecting.
- **Keep your layout.** Choose the original display size or a fixed 1080p, 1440p or 4K desktop. In adaptive mode, Tesser requests a new virtual display size when you finish resizing the window.
- **Copy across desktops.** Transfer plain text, HTML, PNG images, files and folders. Drop files directly into a session to send them to Downloads.
- **Check playback.** Setup downloads the optional AAC runtime. The display menu can show the video format, rendered frame rate and audio status.

## Build and connect

Download the x64 installer from [Releases](https://github.com/LeroChen/Tesser/releases/latest), compare its SHA-256 with `SHA256SUMS.txt` and install for your Windows account. Launch Tesser from Start. Windows Media Foundation may need the HEVC Video Extensions.

Setup fetches the optional AAC decoder from MSYS2 and verifies both the package and the DLL. If offline, cancel the retry and run setup again later to enable sound. The app checks for signed updates by default. You can turn this off in Settings.

<details>
<summary>Build from source</summary>

Use Windows x64, preferably Windows 11, with Git, [Go](https://go.dev/dl/) 1.27.3 or a compatible newer version and [PowerShell](https://github.com/PowerShell/PowerShell/releases) 7.4+.

```powershell
git clone https://github.com/LeroChen/Tesser.git
Set-Location Tesser
./scripts/check.ps1 -WithAudio
./build/windows-amd64/Tesser.exe
```

The script verifies dependencies, runs tests and builds the client. Keep the audio DLL and notice beside the executable. Omit `-WithAudio` on a clean checkout to build without downloading the optional audio runtime.

</details>

1. **On the Mac**, open System Settings → General → Sharing → Screen Sharing. Allow the account you plan to use. High-performance sessions require a supported Apple silicon Mac running macOS Sonoma 14 or later. The physical display may go blank. Check [Apple’s network requirements](https://support.apple.com/guide/mac-help/mchl1883115d/mac) and prefer a trusted wired network.
2. **On Windows**, select **添加 Mac** (Add Mac), verify the hostname or IP address and enter the Mac account short name and password. Select **记住密码** to save credentials in Windows Credential Manager after a successful login.
3. **For direct access**, choose **添加到开始菜单** in the device menu. Use **定位** to locate the shortcut and pin it to Start.

Tesser supports high-performance Mac sessions up to 3840 × 2160. Standard VNC and RDP are outside its scope. Actual frame rates depend on the Mac, network and decoder.

## Session controls

Move the pointer to the top center to reveal the toolbar. Use the pin to keep it visible.

![Floating session controls over a sample background](docs/images/acrylic.png)

| Action | Shortcut |
| --- | --- |
| Toggle fullscreen | <kbd>F11</kbd> or <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>Enter</kbd> |
| Toggle toolbar | <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>M</kbd> |
| Copy, cut, paste on the Mac | <kbd>Win</kbd> + <kbd>C</kbd> / <kbd>X</kbd> / <kbd>V</kbd>. The Windows key maps to Command. |
| Copy, cut, paste in Windows | <kbd>Ctrl</kbd> + <kbd>C</kbd> / <kbd>X</kbd> / <kbd>V</kbd> |
| Copy to Windows | <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>C</kbd> in the Mac window, then paste in Windows |
| Paste from Windows | Copy in Windows, then press <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>V</kbd> in the Mac window |
| Send Control+C to a terminal | <kbd>Ctrl</kbd> + <kbd>C</kbd> |
| Search or add a device | <kbd>Ctrl</kbd> + <kbd>F</kbd> or <kbd>Ctrl</kbd> + <kbd>N</kbd> |

These are the defaults. In **设置 → 键盘与快捷键**, assign Win, Alt or Ctrl to Command, Option and Control. The preview shows the resulting paste shortcuts. Changes apply to all Mac sessions.

Text, HTML and image sync is on by default. Mac copy shortcuts update the Windows clipboard. The Mac paste shortcut imports new Windows content. Use **剪贴板** to turn sync off or transfer files manually. Under **设置 → 键盘与快捷键 → 跨设备快捷键**, pair C and V with Ctrl+Alt, Ctrl+Shift or Ctrl+Alt+Shift. Choose **仅用菜单** for menu-only access. Keep Finder items selected until **可在 Windows 粘贴** appears, then paste in Explorer. Files sent to the Mac go to Downloads. File transfers always copy the source items.

<details>
<summary><strong>Default settings</strong></summary>

Display, mouse and clipboard defaults apply to new sessions. Each Mac can override resolution and full screen separately on its connection page. Select **恢复默认设置** to resume using the defaults. Changes made through the toolbar apply only to the current window. Screenshots use simulated devices and sessions.

![Display, input and clipboard settings](docs/images/settings.png)

![Assign Windows keys to Command, Option and Control](docs/images/keyboard.png)

</details>

## Participate

See the [architecture](docs/architecture.md), [contributing guide](CONTRIBUTING.md) and [code of conduct](CODE_OF_CONDUCT.md). [Report reproducible bugs](https://github.com/LeroChen/Tesser/issues/new/choose) with synthetic data. Follow the [security policy](SECURITY.md) for private reports.

Built with [Go](https://go.dev/) and [MyGo](https://github.com/egoist/mygo). See the [GNU GPL](LICENSE), individual file notices and [third-party credits and licensing](README.third-party.md).
