# 第三方来源与许可 / Third-party notices

## 代码与测试来源

Tesser 早期版本派生自 [MyVNC 0.5.0](https://github.com/si-mods/MyVNC/tree/932d4b206a80a1548c5b8d7e7bcbade90c39199d)。本仓库保留了部分媒体协议、解码、键盘、地址解析和视口测试，以及已知答案向量、纯色流和光标测试样本。当前应用构建不导入 MyVNC。原有文件的授权和署名继续适用，见 [GPL 2.0 全文](LICENSE) 和各文件的 SPDX 标记。

Portions derived from TigerVNC, Copyright (C) 1999-2025 TigerVNC Team and many others, and from TightVNC/RealVNC code it contains. The project retains regression tests and data from MyVNC. Tesser changes include the Windows client, session management, clipboard and media integration.

| 来源 | 用途和许可 |
| --- | --- |
| [TigerVNC](https://github.com/TigerVNC/tigervnc) | 历史 RFB、ARD 与输入兼容性工作，包含 TightVNC 和 RealVNC 来源。GPL-2.0-or-later |
| [remotex](https://github.com/aleonnet/remotex) | ARD 高性能媒体协商与测试参考。[MIT](LICENSES/remotex-MIT.txt) |
| [Lucide](https://lucide.dev) | [界面图标](icons/)，包括 Feather 来源。[许可和署名](icons/LICENSE) |
| [noVNC](https://github.com/novnc/noVNC)、[noVNC-ARD](https://github.com/peetinc/noVNC-ARD) | 协议行为参考 |
| [FFmpeg](https://ffmpeg.org)、[PyCryptodome](https://www.pycryptodome.org) | 测试数据生成和比对工具，应用运行不依赖这些工具 |

## Windows 构建

下表对应应用的 Go 依赖。构建工具还会使用其他模块，具体版本和校验值见 [go.mod](go.mod) 与 [go.sum](go.sum)。

| 模块 | 许可 |
| --- | --- |
| [Go runtime](https://go.dev)、[x/image](https://pkg.go.dev/golang.org/x/image)、[x/net](https://pkg.go.dev/golang.org/x/net)、[x/sys](https://pkg.go.dev/golang.org/x/sys)、[x/text](https://pkg.go.dev/golang.org/x/text) | [BSD-3-Clause](LICENSES/Go-BSD-3-Clause.txt) |
| [MyGo](https://github.com/egoist/mygo) | [MIT](LICENSES/MyGo-MIT.txt) |
| [purego](https://github.com/ebitengine/purego) | [Apache-2.0](LICENSES/purego-Apache-2.0.txt) |
| [klauspost/compress](https://github.com/klauspost/compress) | Zstandard 解压。[许可文本](LICENSES/compress.txt) |
| [NSIS](https://nsis.sourceforge.io/) | Windows 安装器。[许可和组件声明](LICENSES/NSIS.txt) |
| [go-text/typesetting](https://github.com/go-text/typesetting) | [Unlicense OR BSD-3-Clause](LICENSES/go-text.txt) |

## 可选音频组件

源码不包含 FDK AAC DLL。准备脚本从 [MSYS2 UCRT64](https://packages.msys2.org/packages/mingw-w64-ucrt-x86_64-fdk-aac) 获取 2.0.3-1 的未修改二进制并核验包和 DLL。FDK AAC 有单独的[许可和声明](resources/windows-amd64/FDK-AAC-NOTICE.txt)，请同时查阅[上游源码](https://github.com/mstorsjo/fdk-aac/tree/v2.0.3)和 [MSYS2 构建配方](https://github.com/msys2/MINGW-packages/tree/master/mingw-w64-fdk-aac)。

The optional FDK AAC runtime is not part of the source tree. Review its separate redistribution, source availability and patent terms before distributing a package that includes it.

## Windows 安装版

包含 Apache-2.0 依赖的 Tesser 组合程序按 [GPL 第 3 版](LICENSES/GPL-3.0.txt)分发，保留各源码文件的原始许可与署名。参阅 [Apache 的兼容性说明](https://www.apache.org/licenses/GPL-compatibility.html)。安装目录的 Licenses 文件夹包含许可文本。对应源码在同一 Release 的 `Tesser-<版本>-source.zip` 内。

官方安装包和更新归档不携带 FDK AAC DLL。安装时从上游获取该可选组件，校验通过后保存到应用目录。音频组件适用自己的许可，声明随安装程序提供。
