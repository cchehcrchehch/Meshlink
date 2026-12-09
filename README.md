# Meshlink

一套轻量的异地组网工具：节点之间优先 P2P UDP 直连，打洞失败时经由中继节点或信令服务器转发，全程端到端加密。支持 Linux 与 Windows，并提供 Android 端源码。

## 特性

- **P2P 打洞**：节点间 2 秒一次的 UDP 探测，双向应答建立直连，30 秒无响应自动回退
- **多级转发**：选路优先级为「直连 > 中继节点 > 服务器」，数据帧带 TTL 防止环路
- **节点中继**：任意节点可用 `-relay` 声明为中继，为无法直连的节点转发
- **多入口容灾**：`-server` 支持逗号分隔的多个地址或域名，信令断线后指数退避重连并切换入口
- **IPv6 双栈**：每个节点同时获得 `10.42.0.x` 与 `fd42::x` 虚拟地址
- **端到端加密**：X25519 密钥协商 + AES-256-GCM，中继节点只能看到密文
- **单文件部署**：Go 静态编译，无运行时依赖

## 架构

```
                    ┌─────────────────┐
       TCP 信令 ───▶│  信令服务器      │◀─── TCP 信令
       UDP 中继 ───▶│ (注册/地址发现)  │◀─── UDP 中继
                    └─────────────────┘
      节点 A ◀─────── P2P UDP 直连 ───────▶ 节点 B
        │                                      ▲
        └──────▶ 中继节点 C（-relay）──────────┘
```

- **信令服务器**：节点注册、虚拟地址分配、公网 UDP 地址发现、节点表广播、UDP 中继兜底
- **中继节点**：普通节点加 `-relay`，收到目的不是自己的数据帧时按自身路由表继续转发，不触碰加密负载
- **数据平面**：UDP 帧格式为 `类型(1) + TTL(1) + 源节点(8) + 目的节点(8) + nonce(12) + 负载`

### 加密与信任模型

- 每个节点启动时生成临时 X25519 密钥对，公钥经信令服务器交换
- 会话密钥 = `SHA256(ECDH 共享密钥 + 排序后的双方节点 ID)`
- 数据使用 AES-256-GCM 加密，nonce 每条随机
- 节点 ID 由节点名 FNV-1a 哈希得到，信令服务器不认证身份，**适合可信环境自建使用，不适合对公网开放**

## 目录结构

```
cmd/meshlink/          CLI 入口（server / client 两种模式）
internal/client/       节点：注册、打洞、选路、收发
internal/server/       信令服务器与 UDP 中继
internal/proto/        UDP 帧编解码
internal/secure/       X25519 会话密钥与 AES-GCM
internal/signal/       控制面消息
internal/tun/          TUN 设备：Linux / Windows / 其他平台占位
mobile/                gomobile 绑定入口（Android）
android/               Android 工程（VpnService + 单页界面）
.github/workflows/     GitHub Actions 构建配置
```

## 构建

需要 Go 1.22 或更高版本。

```sh
# 当前平台
go build -o meshlink ./cmd/meshlink

# 交叉编译
GOOS=linux   GOARCH=amd64   go build -o meshlink-linux-amd64   ./cmd/meshlink
GOOS=linux   GOARCH=arm64   go build -o meshlink-linux-arm64   ./cmd/meshlink
GOOS=windows GOARCH=amd64   go build -o meshlink-windows-amd64.exe ./cmd/meshlink
GOOS=windows GOARCH=arm64   go build -o meshlink-windows-arm64.exe ./cmd/meshlink
```

运行测试：

```sh
go test ./...
```

## 使用

### 1. 启动信令服务器

需要一台公网可达的机器，同时监听 TCP（信令）与 UDP（数据/中继），默认端口 7800：

```sh
./meshlink -mode server -name relay -listen :7800
```

### 2. 启动节点

```sh
# Linux：需要 root 或 CAP_NET_ADMIN，且安装 iproute2
sudo ./meshlink -mode client \
  -name office \
  -server relay.example.com:7800 \
  -tun ml0
```

```powershell
# Windows：需要管理员权限，wintun.dll 需放在同目录或 PATH 中
.\meshlink-windows-amd64.exe -mode client `
  -name office `
  -server relay.example.com:7800 `
  -tun ml0
```

### 3. 常用参数

| 参数 | 说明 |
| --- | --- |
| `-mode` | `server` 或 `client` |
| `-name` | 节点名，需唯一，用于生成节点 ID |
| `-server` | client 模式：`host:port`，多个入口用逗号分隔，如 `a.example.com:7800,b.example.com:7800` |
| `-listen` | server 模式：监听地址，默认 `:7800` |
| `-tun` | client 模式：TUN 接口名，Linux 默认 `ml0`，Windows 为 Wintun 适配器名 |
| `-relay` | client 模式：允许本节点充当其他节点的中继 |
| `-network` | 网络名，服务器与所有节点需一致；留空表示开放 |
| `-network-secret` | 网络共享密钥，服务器以此为每个节点校验 HMAC |
| `-advertise` | client 模式：代理暴露的子网，逗号分隔的 CIDR |
| `-ui` | client 模式：本地 Web 控制台地址，默认 `127.0.0.1:7801`，留空关闭 |
| `-chat` | client 模式：虚拟网段聊天室，默认开启（监听虚拟 IP:7802） |
| `-share` | client 模式：通过虚拟网段共享的目录（监听虚拟 IP:7803） |
| `-config` | 配置文件路径（JSON），命令行显式参数优先 |

### 5. 网络隔离与认证

服务器与节点使用同一个网络名和密钥后，不同网络互不可见，且服务器会校验节点身份：

```sh
# 服务器
./meshlink -mode server -name relay -listen :7800 \
  -network home -network-secret my-secret

# 节点
./meshlink -mode client -name office -server relay.example.com:7800 \
  -network home -network-secret my-secret
```

校验值为 `HMAC-SHA256(密钥, 节点名 + "\n" + 公钥)`，密钥本身不经过控制通道传输。

### 6. 子网代理

节点可以把本地局域网段暴露给整个虚拟网络，其他节点访问该网段时流量会转发到该节点：

```sh
./meshlink -mode client -name office-gw -server relay.example.com:7800 \
  -advertise 192.168.1.0/24,10.10.0.0/16
```

- 发起方会为本节点自动添加指向 TUN 的子网路由（Linux/Windows）
- Android 会在建立 VPN 时把当时已知的子网加入路由，后续新增子网需重连生效
- 代理节点需要开启内核转发（`net.ipv4.ip_forward=1`）并自行配置 NAT，才能访问其 LAN

### 7. 配置文件

`-config` 支持 JSON 配置，命令行显式给出的参数优先：

```json
{
  "mode": "client",
  "name": "office",
  "servers": "relay.example.com:7800,relay2.example.com:7800",
  "tun": "ml0",
  "relay": true,
  "network_name": "home",
  "network_secret": "my-secret",
  "advertise": ["192.168.1.0/24"]
}
```

```sh
./meshlink -config /etc/meshlink/client.json
```

### 4. 访问对端

节点上线后会打印自己的虚拟地址，例如：

```
节点 "office" 已上线: id=... vip=10.42.0.2 vip6=fd42::2 tun=ml0
```

直接使用虚拟地址互访即可，例如 `ping 10.42.0.3` 或访问 `http://10.42.0.3:8080`。

## 网络端口

| 端口 | 协议 | 用途 |
| --- | --- | --- |
| 7800 | TCP | 节点注册、节点表推送 |
| 7800 | UDP | 打洞探测、加密数据、中继转发 |

服务器需在防火墙放行该端口的 TCP 与 UDP；节点侧需要能主动发起出站 UDP（NAT 环境默认满足）。

## Windows 说明

Windows 端通过 [Wintun](https://www.wireguard.com/wintun/) 提供 TUN 接口：

1. 从 WireGuard 官网下载 `wintun.dll`
2. 放到 `meshlink.exe` 同目录，或加入 PATH
3. 以管理员身份运行

## Android 端

Android 端由两部分组成：

- `mobile/`：Go 核心通过 gomobile 编译为 AAR，导出 `Run(provider, configJSON)` 与 `Stop()`
- `android/`：Java 应用，`MeshlinkVpnService` 实现 `TunProvider`，先由 Go 完成注册取得虚拟地址，再调用 `VpnService.Builder` 建立 VPN 并把 tun fd 交给 Go 核心

界面为单页：服务器地址（支持多入口）、节点名、中继开关、连接/断开、状态显示。

### 构建 APK

需要 JDK 17、Android SDK 34、NDK 26：

```sh
go install golang.org/x/mobile/cmd/gomobile@latest
gomobile init
mkdir -p android/app/libs
gomobile bind -target=android/arm64,android/arm,android/amd64,android/386 -androidapi 24 \
  -o android/app/libs/meshlink.aar ./mobile

cd android && gradle assembleDebug
```

APK 输出在 `android/app/build/outputs/apk/debug/`。构建覆盖 ARM（`armeabi-v7a`、`arm64-v8a`）与 x86（`x86`、`x86_64`）四种 ABI。

仓库内的 GitHub Actions 工作流 `.github/workflows/android.yml` 会在推送代码时自动完成上述步骤，打 `v*` 标签时还会把 APK 附加到对应 Release。需要注意：推送 `.github/workflows/` 下的文件要求 Token 具有 `workflow` 权限，或使用有写权限的部署密钥。

Android 端最低支持 Android 7.0（API 24）。

## 中转节点部署（systemd 安装包）

Release 中的 `meshlink-relay-linux-<arch>-v0.1.0.tar.gz` 是完整安装包，内含二进制、systemd 服务、安装脚本和默认配置：

```sh
tar -xzf meshlink-relay-linux-amd64-v0.1.0.tar.gz -C /tmp/meshlink-relay
cd /tmp/meshlink-relay
sudo ./install.sh relay        # 信令服务器 + 中继，默认监听 :7800
# 或安装为中继节点（需自行填写 /etc/meshlink/node.env 里的 SERVER）
sudo ./install.sh node
```

安装后的目录布局：

| 路径 | 内容 |
| --- | --- |
| `/usr/local/bin/meshlink` | 二进制 |
| `/etc/meshlink/relay.env` | 服务器配置（`NAME`、`LISTEN`） |
| `/etc/meshlink/node.env` | 节点配置（`NAME`、`SERVER`、`TUN`、`RELAY_ARG`） |
| `/etc/systemd/system/meshlink-relay.service` | 中服务器服务 |
| `/etc/systemd/system/meshlink-node.service` | 节点服务，已授予 `CAP_NET_ADMIN` 和 `/dev/net/tun` |

常用命令：

```sh
systemctl status meshlink-relay
journalctl -u meshlink-relay -f
systemctl restart meshlink-relay
```

## Docker 部署

镜像支持 `linux/amd64` 与 `linux/arm64`，包含 `iproute2`，服务器与节点两种模式共用同一镜像。

```sh
docker pull ghcr.io/cchehcrchehch/meshlink:latest

# 中转服务器
docker run -d --name meshlink-relay --restart unless-stopped \
  -p 7800:7800/tcp -p 7800:7800/udp \
  -e MODE=server -e NAME=relay -e LISTEN=:7800 \
  ghcr.io/cchehcrchehch/meshlink:latest

# 可中继的节点（需要 TUN 与网络管理权限）
docker run -d --name meshlink-node --restart unless-stopped \
  --cap-add NET_ADMIN --device /dev/net/tun \
  -e MODE=client -e NAME=gateway -e SERVER=relay.example.com:7800 -e RELAY=true \
  ghcr.io/cchehcrchehch/meshlink:latest
```

也可以直接用 `docker-compose.yml`：

```sh
docker compose up -d            # 仅启动中转服务器
docker compose --profile node up -d   # 同时启动示例节点
```

环境变量：`MODE`（server/client）、`NAME`、`LISTEN`（server）、`SERVER`（client）、`TUN`、`RELAY`（true/false）。

### 8. 大厅：控制台、聊天室与文件共享

节点启动后默认在 `127.0.0.1:7801` 提供 Web 控制台，功能对应 MCTier 的大厅视图：

```sh
# 启动节点，自动开启控制台与聊天室
./meshlink -mode client -name alice -server relay.example.com:7800 \
  -network home -network-secret my-secret

# 额外共享本地目录，供同网络成员下载
./meshlink -mode client -name alice -server relay.example.com:7800 \
  -network home -network-secret my-secret -share /srv/files
```

浏览器打开 `http://127.0.0.1:7801`：

- **成员**：显示在线节点、虚拟 IP、当前路径（`direct` / `relay:节点名` / `server`）、RTT、代理子网
- **聊天室**：消息通过虚拟网段点对点转发（`虚拟IP:7802`），不经过信令服务器
- **文件共享**：列出 `-share` 目录内容，下载地址为 `http://本机虚拟IP:7803/文件名`，其他成员同样可通过虚拟网段访问

聊天室与文件共享都监听在虚拟地址上，因此只在组网内部可达。控制台本身只监听本机回环地址，不对外暴露。

## 已知限制

- 数据面（打洞、中继、加密收发）尚未在真实设备上做端到端联调，目前验证覆盖编译、单元测试与信令注册流程
- 节点密钥对每次启动重新生成，重启后其他节点会自动重建会话
- 暂不支持 macOS、iOS 与鸿蒙
- 网络密钥只做节点准入校验，控制通道仍未加密（建议在内网使用或前置 TLS 代理），且没有按节点粒度的访问控制

## 安全提示

- 不要在公网直接暴露未加固的信令服务端口，建议配合防火墙白名单或内网部署
- 推送代码用的 Token 与部署密钥请在构建完成后及时撤销
