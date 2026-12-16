<div align="center">

<img src="assets/fly.png" width="84" alt="轻传纸飞机图标">

# 轻传 Fly

**在 Windows 和 iPhone 之间传文字、照片和文件。**

同一局域网，首次扫码，以后打开 Safari 书签就能重连。

[**下载 Windows 安装版**](https://github.com/DUAN-MEiSHOU/Fly-Transper/releases/latest/download/Fly-Setup-x64.msi)　·　[**下载单文件便携版**](https://github.com/DUAN-MEiSHOU/Fly-Transper/releases/latest/download/Fly.exe)　·　[更新记录](https://github.com/DUAN-MEiSHOU/Fly-Transper/releases)

<img src="docs/banner.png" width="100%" alt="一架蓝色纸飞机在手机和电脑间传递文件">

Windows x64　 ·　 iPhone Safari　 ·　 免登录　 ·　 无云端中转

[MIT 开源许可](LICENSE)

</div>

## 选择一个版本

| | 安装版 · MSI | 便携版 · EXE |
| --- | --- | --- |
| 适合 | 经常在这台电脑上使用 | 想直接运行或随身携带 |
| 下载大小 | 约 2.62 MB | 约 7.26 MB |
| 打开方式 | 当前用户的开始菜单、桌面快捷方式 | 双击 Fly.exe |
| 移除 | Windows 设置 → 应用 → 已安装的应用 | 退出后删除 EXE |

两版使用同一个程序和当前 Windows 用户的配对记录。**更新前请保存文件，退出正在运行的旧版。** 安装包和程序未做数字签名，可对照 [SHA256SUMS.txt](https://github.com/DUAN-MEiSHOU/Fly-Transper/releases/latest/download/SHA256SUMS.txt) 核对下载文件。

## 第一次连接

1. **电脑打开轻传。** 让两台设备接入同一可信局域网。如果 Windows 询问网络权限，仅允许可信的专用网络。
2. **手机扫码。** 用 iPhone 相机扫描电脑页面上的二维码，在 Safari 普通标签页打开。确认电脑出现「已记住这台手机」。
3. **收藏当前页面。** 配对完成后，在 Safari 分享菜单中添加书签。下次启动轻传，打开书签或切回这个页面即可。

> 轻传不会唤醒关闭的 Safari，也不会自行开机启动。一个配对码只能绑定一个浏览器，请勿分享。

## 两端界面

<table>
<tr><td width="72%" align="center"><strong>电脑 · 浅色</strong></td><td align="center"><strong>手机 · 深色</strong></td></tr>
<tr><td valign="top"><img src="docs/desktop.png" width="100%" alt="电脑页面，包含配对状态、剪贴板发送和双向传输记录"></td><td valign="top"><img src="docs/mobile.png" width="100%" alt="手机页面，包含文字输入、文件下载和复制"></td></tr>
</table>

界面跟随系统配色。截图来自运行中的轻传，手机端使用 Chrome 移动视窗和演示数据。

## 日常操作

| 想做什么 | 操作 |
| --- | --- |
| 把电脑上的一段文字发到手机 | 勾选「全局快捷发送」，在其他应用复制后按 <kbd>Ctrl</kbd> + <kbd>Alt</kbd> + <kbd>J</kbd> |
| 发送编辑好的文字 | 点击「发送文字」，电脑也可按 <kbd>Ctrl</kbd> + <kbd>Enter</kbd> |
| 传文件、照片或截图 | 点「选择文件」即上传。电脑还支持拖放和粘贴截图 |
| 保存收到的文件 | 点「下载」。iPhone 可在 Safari 下载列表或「文件」中查看 |
| 重新打开或退出 | 单击 Windows 托盘图标打开页面，右键可退出。也可再次双击程序 |
| 更换手机 | 先保存文件，再从电脑「解除配对」并重新扫码。解除会清空记录 |

全局快捷发送默认关闭，只在按下快捷键时读取文字。手机离线时，发出的内容仍留在本次会话。退出程序会清空临时记录，保留配对。电脑页面失联约两分钟且没有文件传输时程序会自动退出。

## 使用边界

- **只在可信局域网中传普通内容。** HTTP 未加密，避免传输密码、令牌、身份证件或机密资料。详见[信息安全分析](SECURITY.md)。
- 传输记录最多 100 条，合计 2 GiB，单条文字最多 64 KiB。请留足电脑临时盘空间。大文件传输时保持两端页面打开、手机亮屏，不支持断点续传。
- 便携版也会在当前用户目录保存配对。若要一并移除，卸载或删除程序前先在电脑解除配对，并在 Safari 清除此站点的数据。

<details>
<summary><strong>连接问题与配对恢复</strong></summary>

- 手机通过电脑私有 IPv4 和端口 43827 访问。电脑地址改变、清除网站数据、切换浏览器或使用无痕模式可能需要重新扫码。建议给常用电脑保留固定局域网地址。
- 扫码打不开时，确认页面地址对应当前 Wi-Fi。检查专用网络防火墙、访客隔离、代理及 VPN。多网卡环境可能选错地址。切换网络后请退出再打开。
- 配对记录损坏时，退出后移走 `%APPDATA%\FlyTransfer\pair.dat` 并重新扫码。

</details>

<details>
<summary><strong>从源码构建与测试</strong></summary>

在 Windows x64 上使用 Go 1.27.5、go-winres 0.3.3 和 WiX Toolset 4.0.6。将 go-winres 和 wix 加入 PATH，或用脚本的 -Winres 和 -Wix 参数指定路径。

```powershell
go install github.com/tc-hib/go-winres@v0.3.3
go mod verify
./packaging/build.ps1
python -X utf8 smoke.py output/Fly.exe --idle
```

脚本生成图标及版本资源，执行 Go 测试和静态检查，并将 EXE、MSI、校验文件写入 output。需要验证托盘时，可在交互式 Windows 桌面设置环境变量 FLY_TEST_TRAY=1 再运行测试。

浏览器测试需要 Chrome、Python Playwright、NumPy、OpenCV 和可用的私有 IPv4。测试端口为 43828，配对文件单独存放。将 --idle 改成 --docs 可重新生成两端截图。图标源文件为 assets/fly.svg，使用 Node.js 和 sharp 运行 packaging/icon.cjs 可重新导出 PNG 和多尺寸 ICO。

</details>

## 开源许可

轻传的源码和项目自有文档采用 [MIT 许可证](LICENSE)。使用、修改或分发时请保留版权和许可声明。

第三方组件沿用各自的 MIT 许可声明。[go-qrcode](LICENSE-qrcode.txt) · [js-sha256 0.11.1](third_party/LICENSE-sha256.txt)
