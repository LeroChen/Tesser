# 发布核对表

## 源码

- 确认 Git 根目录只包含 Tesser。检查 `git remote -v`、`git status --short` 和 `git diff --cached --stat`。预览源码归档和说明文档中的链接。
- 运行 `./scripts/audit.ps1`。该脚本检查索引中的路径、常见凭据格式和本机用户路径，不能代替人工审查。若密钥曾进入公开历史，先撤销和轮换。
- 核对历史回归测试、媒体和 UI 素材来源，检查 [第三方说明](../README.third-party.md)。在托管平台启用私下漏洞报告，设置只读工作流权限并保护主分支。
- 在干净的 Windows x64 克隆中执行 `./scripts/check.ps1 -WithAudio -NativeWindows`，记录工具版本和跳过的测试。按[测试说明](testing.md)完成人工检查。

### 版本记录

在 `mygo.json` 中更新产品版本，同步更新两份 README 的版本徽章，并在 [CHANGELOG.md](../CHANGELOG.md) 顶部追加同名版本条目。保留既有版本的条目与标签。源码发行版使用 `v<版本>` 标签，指向通过 Windows 检查的提交。发布说明标明交付内容、构建方法和已知限制。

## 二进制

- 核对产品版本、标签、变更记录和构建提交。保留可重建该二进制的对应源码。
- 先处理第三方许可兼容性和音频再分发要求。准备完整许可文件与声明。源码工作流不会上传 DLL、可执行文件或安装包。
- 检查签名状态，未签名时明确说明。为实际发布的每个文件计算 SHA-256，校验解压、全新启动、升级与卸载。确认安装包不会包含本机设备配置。

## 签名更新

首个支持自动更新的 Windows 发行版需要绑定一个公开的 GitHub Releases 仓库和一把长期公钥。未配置公钥和更新源的构建不会发起更新请求。不要使用临时密钥发布。

1. 在可信的构建机上用 `go tool mygo keygen -o <仓库外的密钥目录>` 生成 Ed25519 密钥对。私钥单独备份，丢失私钥会使已安装的客户端无法验证新版本。
2. 运行 `./scripts/configure-updates.ps1 -Repository LeroChen/Tesser -PublicKeyFile <目录>/mygo-update.pub`。检查并提交 `mygo.json` 的公开配置。已发布后保持仓库、应用标识和公钥稳定。
3. 每次发版更新 `mygo.json` 的版本，在 `CHANGELOG.md` 增加对应的二级版本标题。先执行上述源码与二进制检查。仅在可信的签名步骤中通过密钥管理器注入环境变量 `MYGO_UPDATER_PRIVATE_KEY`，值为私钥文件的内容。禁止向外部 PR 工作流提供密钥。
4. 运行 `./scripts/build-release.ps1`，完成后清除签名环境变量。脚本只在本地生成和核对文件。用 `-SkipInstaller` 可以单独验证更新包。更新包签名和 Windows Authenticode 属于两项独立检查。
5. 确认许可和再分发条件后，在同一仓库的 `v<版本>` 稳定版 Release 附上安装程序、`update-windows-amd64.json`、`tesser-<版本>-windows-amd64.tar.gz` 和对应源码。保持构建文件原名，设为最新稳定版。首版仅用完整更新包。
6. 在独立测试目录用上一版本验证手动和自动更新，确认修改归档字节会导致拒绝安装。检查升级后的音频、配置、快捷方式和旧版本回退。
