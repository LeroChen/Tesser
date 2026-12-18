; Keep the optional codec outside the payload and the updater's file list.
LangString CodecInstall ${LANG_SIMPCHINESE} "正在从 MSYS2 获取并校验远程音频组件…"
LangString CodecInstall ${LANG_ENGLISH} "Downloading and verifying the remote audio component from MSYS2..."
LangString CodecUnavailable ${LANG_SIMPCHINESE} "远程音频组件下载或校验失败。是否重试？取消后仍可使用远程桌面，稍后可重新运行安装程序补装音频。"
LangString CodecUnavailable ${LANG_ENGLISH} "Could not download or verify the optional audio component. Retry? Cancel to continue without sound. Run setup again later to install audio."

!macro customInstall
  DetailPrint "$(CodecInstall)"
  retryAudio:
  ExecWait '"$INSTDIR\Tesser.exe" --install-audio' $0
  IfErrors 0 +2
  StrCpy $0 1
  StrCmp $0 0 doneAudio
  MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(CodecUnavailable)" /SD IDCANCEL IDRETRY retryAudio
  doneAudio:
!macroend
