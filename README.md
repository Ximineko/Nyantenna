# Nyantenna

[![License: PolyForm Noncommercial 1.0.0](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-blue.svg)](https://polyformproject.org/licenses/noncommercial/1.0.0)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)
[![Nuxt 4](https://img.shields.io/badge/Nuxt-4-00DC82?logo=nuxt.js)](web-next/package.json)

把插着 SIM 卡的蜂窝模组或 USB 读卡器接到 Linux 主机，就可以用浏览器管理它。你可以在「短信」里收发消息，在「电话」里用 SIM 卡的号码拨打和接听电话，也可以把来信和来电通知推送到 Telegram。网页电话需要运营商为这张卡开通 Wi-Fi Calling（VoWiFi）。

<img src="docs/images/phone.png" alt="Nyantenna 网页电话：选择设备后可输入号码拨出，或点击连接等待来电" width="820">

## 快速开始

### 1. 按设备选下载包

从 [Releases](https://github.com/Ximineko/Nyantenna/releases) 选择与主机架构匹配的 Linux 文件（`amd64`、`arm64` 或 `armv7`）。**本文截图来自当前分支**，较早发布的版本可能还没有网页电话或新版 Telegram 菜单。

| 你接入的设备 | 选哪个文件 | 使用前要知道 |
| --- | --- | --- |
| 带 SIM 卡的 USB 蜂窝模组，如 Quectel EC20、EC25、EG25 | 普通 Linux 版 | 支持 AT、QMI、MBIM；可用功能取决于模组。 |
| USB 智能卡读卡器，主机是 Debian、Ubuntu 或 Raspberry Pi OS | 文件名以 `_pcsc` 结尾 | 安装 `libpcsclite`、CCID 驱动并启动 `pcscd`。读卡器没有基带，添加设备时须手工填写 IMEI。 |
| USB 智能卡读卡器，主机是 OpenWrt 等 musl 系统 | 文件名以 `_pcsc_musl` 结尾 | 同样需要运行 `pcscd` 并安装 CCID 驱动。 |

### 2. 启动并登录

把下载的二进制文件重命名为 `nyantenna`。参照[示例配置](packaging/openwrt/nyantenna/files/config.yaml)创建 `config.yaml`，**启动前先改掉 `web.password` 的示例密码**。如果只打算通过本机或 SSH 访问，将 `server.port` 设为 `"127.0.0.1:7575"`。

```bash
chmod +x ./nyantenna
./nyantenna -c ./config.yaml
```

在运行服务的主机上打开 `http://127.0.0.1:7575/`，用配置中的账号登录。如果服务在树莓派上，在自己的电脑上运行以下命令，将 `user@host` 换成树莓派的 SSH 用户和地址，再打开 **`http://localhost:17575/`**：

```bash
ssh -N -L 17575:127.0.0.1:7575 user@host
```

**直接通过 HTTPS 访问（无需 SSH 隧道）：** 在 `config.yaml` 的 `server` 段填写服务器证书链和对应私钥的 PEM 文件路径，重启 Nyantenna：

```yaml
server:
  port: "0.0.0.0:7575"
  tls_cert_file: tls/server.crt
  tls_key_file: tls/server.key
```

相对路径以 `config.yaml` 所在目录为准。两个字段都不填时使用 HTTP；只填一个、证书不可读或密钥不匹配时启动失败，不回退到 HTTP。配置成功后通过 `https://主机名或IP:7575/phone` 打开电话页，WebSocket 自动使用 WSS。证书的 SAN 必须包含访问时使用的域名或 IP。使用自建 CA 时，要在访问设备上信任它的**公开根证书**，不要分发私钥或把证书警告当作正常步骤。

### 3. 添加第一张卡

打开 **设备 → 扫描**，选择模组或读卡器并添加。如果要使用网页电话，在设备操作菜单中选 **开启 VoWiFi**，等设备概览显示 IMS 已注册后，再进入电话页。纯读卡器没有蜂窝信号是正常现象，不代表 Wi-Fi Calling 离线。

## 日常使用

- **收发短信：** 打开「短信」，按设备和联系人查看会话。发送状态反映当前处理结果；运营商接受请求并不等于对方手机已经收到。
- **拨打电话：** 打开「电话」，选好设备，输入号码后点绿色拨号键。首次通话时允许浏览器使用麦克风。
- **接听电话：** 在电话页先点「连接」，保持页面打开。来电时可接听或拒接；通话中关闭页面会挂断。
- **管理 eSIM 和代理：** 支持 eSIM 的设备可以下载、启用或删除配置；有蜂窝数据接口的模组还可以提供 SOCKS5 或 HTTP 代理。纯读卡器本身不提供数据网卡。

**能打开后台，为什么不能打电话？** 浏览器不允许普通局域网 HTTP 页面使用麦克风。请使用上面的 `localhost` 隧道，或给后台配置浏览器信任的 HTTPS；直接访问 `http://局域网IP:7575` 不适用于网页电话。

## 用 Telegram 接收通知

1. 在 **设置 → 通知** 填写 **Bot Token** 和 **Chat ID**。点「发送测试消息」会按当前表单发送一条消息，不会保存，也不会启用正式通知。
2. 收到测试消息后，打开「启用 Telegram 通知」并点「保存」。新短信、来电以及每张卡的网络状态变化都会推送到这个会话。短信通知含正文，建议使用私聊。
3. 在会话中发送 `/start` 或 `/help` 打开按钮菜单。用 `/number` 查单台设备的本机号码；用 `/sms <设备ID> <对方号码>` 查最近 5 条往来短信。群聊不填 **Admin ID** 时只收通知；填写后，只有指定用户可以执行命令。

<img src="docs/images/telegram-settings.png" alt="Telegram 通知设置：填写 Bot Token 和 Chat ID 后，可以先发送测试消息，再启用并保存" width="820">

蜂窝「有信号／没信号」按运营商网络注册状态判断；Wi-Fi Calling「在线／离线」按 IMS 注册状态判断。首次确认及后续变化各通知一次，纯读卡器只报告 Wi-Fi Calling 状态。

<details>
<summary>进阶：编译与 VoWiFi 故障排查</summary>

自行构建时，需先接入兼容的 VoWiFi 重构模块并生成前端资源。步骤见[发布构建流程](.github/workflows/binary-release.yml)。普通版与 PC/SC 版的 Go 构建命令分别为：

```bash
CGO_ENABLED=0 go build -tags "with_utls nomsgpack" ./cmd/nyantenna
CGO_ENABLED=1 go build -tags "with_utls nomsgpack pcsc" ./cmd/nyantenna
```

VoWiFi 状态里的 `ims_ready` 是 IMS 已注册，`sms_ready` 表示当前隧道、注册和本地短信接收器都已就绪，不保证运营商已经投递。收件时，SIP `200 OK` 回应的是请求本身；Nyantenna 另在 SQLite 提交短信或长短信分段后才向 SMSC 回 RP-ACK。写入失败则回临时 RP-ERROR，允许网络重投。分段和去重记录保留最多七天（下一次收件时清理）。

排查异常重注册时，查看 `IMS REGISTER attempt` 的 `reason`：`binding_refresh` 是绑定续期，`options_ping_failed` 是连续 OPTIONS 保活失败后的恢复。比对入站 SIP `MESSAGE`、短信中心时间和数据库 `created_at` 可以区分下行延迟与本机处理延迟。

排查来电直进语音信箱：比较 `IMS REGISTER sent`（`security_verify=true`）的 `contact_port` 和 `IMS 入站通道就绪` 的 `port_us`。受保护 REGISTER 的 Contact 必须公布 UE 服务端口；它不是发 REGISTER 的 `port_uc`（[3GPP TS 24.229，Rel-16，PDF 第 106 页](https://www.etsi.org/deliver/etsi_ts/124200_124299/124229/16.16.00_60/ts_124229v161600p.pdf#page=106)）。重注册若重新协商服务端口，已启用的接收监听须随之更新。注册成功或端口一致都不能替代真实来电、接听和双向音频验证。

</details>

## 技术栈

Go 1.26+（Gin、GORM、Viper、euicc-go） · Nuxt 4 + Nuxt UI 4 · SQLite（`data/nyantenna.db`）

## 项目来源

**本项目是 [VoHive](https://github.com/iniwex5/vohive)（作者 iniwex5）的二次开发**，沿用原作者选用的
[PolyForm Noncommercial License 1.0.0](LICENSE)。按协议 *Notices* 条款，分发时须保留署名声明：

> Required Notice: Copyright iniwex5 (https://github.com/iniwex5/vohive)

该声明在 [LICENSE](LICENSE) 中原样保留，再分发时请勿移除或修改。

## 免责声明

- **用途定位**：本项目面向个人学习与技术研究，不建议用于生产环境；部署与使用风险由使用者自行承担。
- **合规使用**：使用者须自行确保符合所在地区的法律法规及电信运营商服务条款，不得用于任何违法违规用途。因违规使用产生的一切责任由使用者自行承担，与本项目作者及贡献者无关。
- **非官方项目**：与 Quectel 及任何模组/芯片厂商均无关联或授权关系。
- **无担保**：本软件按"现状"提供，不附带任何明示或暗示的担保。因使用或无法使用本软件造成的任何直接或间接损失，作者及贡献者不承担责任。

### 关于 VoWiFi 库

VoHive 依赖的 `github.com/iniwex5/vowifi-go` 模块并未公开，本项目无法获得其源码。

因此本项目使用的是**按原作者思路独立实现的重构版**：以公开的协议规范（3GPP TS 24.011 / 24.229 /
24.341 / 33.203、RFC 3261 / 5448 / 7296 等）为准绳重新实现，**非**原版 `vowifi-go` 库本身。

- 不是等价替换，行为与原版并不一一对应，功能仍在逐步补齐
- 相关缺陷请勿反馈给 VoHive 原作者——那不是原版代码的行为

## License

沿用上游 [PolyForm Noncommercial License 1.0.0](LICENSE)，**仅限非商业用途**，禁止任何形式的商业使用。

本项目作为衍生作品，无权单独授出超出该协议范围的权利；如需商业授权请联系上游原作者。
再分发时请保留 LICENSE 中的 `Required Notice`。
