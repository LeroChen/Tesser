# 验证与测试资料

在 Windows x64、PowerShell 7.4 或更高版本中执行。标准检查使用本机回环连接和模拟账户，不需要连接真实 Mac。

~~~powershell
./scripts/check.ps1 -WithAudio
./scripts/check.ps1 -WithAudio -NativeWindows
~~~

第二条增加独立的隐藏窗口测试，需要交互式 Windows 桌面。CI 不依赖交互桌面。GPU 和可选解码器缺失时部分硬件用例会跳过。需要 GPU 的本地压力测试可在单独的 PowerShell 会话中运行。

~~~powershell
$env:CGO_ENABLED = '0'
$env:TESSER_STRESS = '250'
$env:TESSER_WANT_GPU = '1'
go test ./internal/mf -count=1 -v -timeout 3m
~~~

## 音频与截图

`-WithAudio` 从 MSYS2 下载指定版本的 FDK AAC 包，先验证压缩包再验证解压的 DLL。已有离线包时，先在 PowerShell 运行以下命令。Go 模块首次使用也需要下载，已有完整模块缓存时可离线运行。

~~~powershell
./scripts/prepare-audio.ps1 -Archive ./mingw-w64-ucrt-x86_64-fdk-aac-2.0.3-1-any.pkg.tar.zst
./scripts/check.ps1 -WithAudio
~~~

运行以下测试生成 README 的示例图。输出目录由系统临时分配，使用模拟的设备和会话。检查 `devices.png`、`devices-dark.png`、`acrylic.png`、`settings.png` 后再更新 `docs/images/`。

~~~powershell
$shots = [IO.Directory]::CreateTempSubdirectory('tesser-docs-')
$previous = $env:TESSER_SHOT
try {
    $env:TESSER_SHOT = $shots.FullName + [IO.Path]::DirectorySeparatorChar
    go test . -run '^(TestLibraryThemes|TestToolbarAcrylic|TestSettingsPanel)

- `internal/mf/testdata/grid444.h265` 是 1920 × 1080 的 8 × 8 合成色块，使用全范围 BT.709 和 HEVC 4:4:4。用带 libx265 的 FFmpeg 运行 `./scripts/generate-grid.ps1` 重新生成。测试根据色块坐标独立计算期望颜色，检查色度、行跨度和裁剪。编码器版本可能影响文件哈希。
- `red*` 是纯色测试流。`rfb/testdata/` 仅包含压缩的箭头和文本光标像素及透明度。协议回归向量和这些历史样本的出处见[第三方说明](../README.third-party.md)。
- `go generate .` 根据绘图代码生成应用标记与三种设备图标。生成文件随源码提供，使干净克隆也可以直接编译。

## 发布前的真机检查

在获得设备使用者同意后，用测试账户和无敏感信息的文件检查首次登录、保存与忘记密码、窗口和全屏切换、跨 DPI 拖动、声音、两台 Mac 同时连接、取消传输以及断网重连。单独确认 Finder 只提供文件名时的回退流程。将模拟结果和真机结果分开记录。 -count=1
    $shots.FullName
} finally {
    $env:TESSER_SHOT = $previous
}
~~~

## 资料来源

- `internal/mf/testdata/grid444.h265` 是 1920 × 1080 的 8 × 8 合成色块，使用全范围 BT.709 和 HEVC 4:4:4。用带 libx265 的 FFmpeg 运行 `./scripts/generate-grid.ps1` 重新生成。测试根据色块坐标独立计算期望颜色，检查色度、行跨度和裁剪。编码器版本可能影响文件哈希。
- `red*` 是纯色测试流。`rfb/testdata/` 仅包含压缩的箭头和文本光标像素及透明度。协议回归向量和这些历史样本的出处见[第三方说明](../README.third-party.md)。
- README 截图来自 `TestSessionLibrary` 的示例设备。设置环境变量 `TESSER_SHOT` 为仓库外的文件名前缀后运行 `go test . -run '^TestSessionLibrary$' -count=1`。选择生成的 `multi.png` 后缀文件。
- `go generate .` 根据绘图代码生成应用标记与三种设备图标。生成文件随源码提供，使干净克隆也可以直接编译。

## 发布前的真机检查

在获得设备使用者同意后，用测试账户和无敏感信息的文件检查首次登录、保存与忘记密码、窗口和全屏切换、跨 DPI 拖动、声音、两台 Mac 同时连接、取消传输以及断网重连。单独确认 Finder 只提供文件名时的回退流程。将模拟结果和真机结果分开记录。
