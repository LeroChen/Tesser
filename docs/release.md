# 发布 Windows x64 版本

安装包通过 GitHub Releases 分发。程序使用 MyGo 的 Ed25519 更新签名。Windows Authenticode 单独配置。0.0.1 的安装程序和主程序未做 Windows 代码签名。

## 发布前

1. 核对 `mygo.json`、两份 README 的版本徽章和下载链接、`CHANGELOG.md` 顶部的版本。保留已经发布的版本标签。
2. 核对[第三方许可](../README.third-party.md)、源码来源和资源。提交后运行 `./scripts/audit.ps1` 和 `./scripts/check.ps1 -WithAudio -NativeWindows`，按[测试说明](testing.md)记录真机检查和跳过项。
3. 在 Windows x64 上运行 `./scripts/build-release.ps1 -SmokeTest`。它用独立的应用标识、安装目录和快捷方式静默安装、覆盖安装并卸载，核对主程序、音频 DLL、许可、开始菜单和系统卸载记录。GitHub Actions 也会执行此检查，不使用私钥。可用 `-NsisArchive` 指定本地 NSIS 3.13 ZIP，脚本会校验 SHA-256。
4. 确认待发布提交的 Windows 检查通过。只对审核过的提交使用签名密钥。不要把密钥交给拉取请求、未审核的构建或第三方脚本。

## 签名和校验

保持应用标识、更新仓库和公钥稳定。在受信任的 Windows 构建机上，用 PowerShell 7.4 或更新版本运行 `./scripts/build-release.ps1 -LocalKey`。此选项从当前用户的 `%LOCALAPPDATA%\TesserRelease\update.dpapi` 读取由 Windows DPAPI 保护的 Ed25519 私钥。密钥只在构建进程中解密。也可由密钥管理器提供 MyGo 所需的 `MYGO_UPDATER_PRIVATE_KEY`，省略 `-LocalKey`，使用后清除环境变量。

请用独立的安全密钥库备份长期私钥。单独复制 DPAPI 文件无法保证换机可用。丢失密钥后，已安装的客户端无法验证用新密钥签发的更新。已有渠道不能用重新生成密钥的方式恢复。

脚本从 HEAD 的 Git 归档构建，检查版本和更新 URL，校验绑定应用标识、版本、目标平台和归档摘要的签名。输出在 `dist/<版本>-<提交号>/`。签名工具也可单独运行。

~~~powershell
go run ./scripts/verifyupdate <清单路径> <更新归档路径>
~~~

## 发布与复核

在同仓库的 `v<版本>` 稳定 Release 上传安装程序、对应源码 ZIP、校验文件、更新归档和清单。保持生成的文件名，最后上传更新清单。只推荐用户下载安装程序。发布说明应列出 Windows 签名状态、音频联网要求、源码提交和文件摘要。发布后实际下载并复核，确认最新稳定版的更新清单可访问。不要静默覆盖已经发布的二进制文件。

0.0.1 是在原有源码 Release 上补发的首个安装版。GitHub 自动生成的 Source code 对应原始标签。安装版对应同页的 `Tesser-0.0.1-source.zip` 和发布说明中指定的提交。

后续版本在隔离环境用上一稳定版测试手动及自动更新，核对签名拒绝、启动失败回退、声音、配置和快捷方式保留情况。
