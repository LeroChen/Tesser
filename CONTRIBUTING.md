# 参与 Tesser

Tesser 专注于 Windows 控制 Mac。修复缺陷时请附复现步骤。改变剪贴板、登录、按键映射或传输默认行为前，先在 Issue 中描述用户场景和兼容性影响。涉及安全或隐私的问题请使用[私下报告流程](SECURITY.md)。

## 本地开发

1. 使用 Windows x64、PowerShell 7.4 和 Go 1.27.3 或兼容的更新版本。阅读[架构说明](docs/architecture.md)了解窗口、协议和解码的职责。
2. 从主分支创建主题分支。把改动限制在同一个问题，增加能复现原问题的测试。运行 `gofmt` 格式化改动。
3. 执行 `./scripts/check.ps1 -WithAudio`。涉及原生窗口时加上 `-NativeWindows`。更多验证见[测试说明](docs/testing.md)。
4. 仅暂存准备提交的文件，执行 `git diff --cached --check` 和 `./scripts/audit.ps1`。手动检查图片、测试流和二进制资源的来源与内容。
5. 在 PR 中说明改变的行为、验证环境、未覆盖的路径和回退方式。界面改动请使用模拟数据，附亮暗主题和相关缩放比例的截图。

## 约定

- 默认的 `go test ./...` 不应接触真实 Mac、个人凭据或剪贴板。用 `internal/ardtest`、临时目录和合成数据复现问题。
- 不提交编译产物、下载的运行库、测试录像或个人配置。新增依赖或素材时同步更新许可、来源和可重复生成方式。
- 使用仓库固定的 `go tool mygo`。升级框架时检查配置、凭据命名、窗口行为和生成资源是否兼容。
- 请仅提交有权按本项目相应许可分发的内容，并保留原作者署名。

English contributions are welcome. Keep changes focused, include regression tests with synthetic data, run the checks above and disclose any skipped hardware or integration tests.
