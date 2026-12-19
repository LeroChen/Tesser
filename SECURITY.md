# 安全与隐私 / Security

## 私下报告

如果仓库的 Security 页面有 **Report a vulnerability**，请用该入口私下报告。若入口不可用，请先在公开 Issue 中请求私下联系方式，省略漏洞细节、复现材料和受影响设备信息。请勿在公开 Issue、PR、日志或截图中附带用户数据。

Use GitHub private vulnerability reporting when available. Otherwise, request a private contact without posting technical details or personal data. Include the affected build or commit, a minimal synthetic reproduction, expected impact and mitigations in the private report.

## 使用边界

- 只连接已授权且确认身份的 Mac。使用可信网络或已配置的专用网络，避免把屏幕共享端口直接暴露到公网。加密连接不能代替对目标设备身份的核验。
- 记住密码时使用 Windows 凭据管理器。设备配置保存在 `%APPDATA%\Tesser`，可能包含设备名、账户名、地址和封面。移交电脑前在应用中忘记密码并清理个人配置。
- 「自动同步文本和图片」默认开启，可能传递密码或验证码并覆盖原剪贴板。连接不受信任的设备前，请在「设置」关闭此项。文件接收缓存位于 `%LOCALAPPDATA%\Tesser\Clipboard`，超过 48 小时的旧批次在下一次成功接收时清理。不要把缓存当成永久存储。
- 对外提供诊断时请使用模拟设备，移除地址、主机名、账户、令牌、真实路径、屏幕内容和剪贴板数据。请勿附上凭据导出、内存转储或原始网络捕获。
- 使用与源码锁定版本匹配的音频 DLL。校验失败时先核实文件来源，不要取消校验。

当前维护范围为主分支和最近发布的版本。报告问题时请提供具体提交或构建哈希，同一产品版本可能对应多次构建。
