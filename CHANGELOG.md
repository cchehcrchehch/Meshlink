# Changelog

## 0.1.0

### 构建与发布
- 发布三端构建产物：Linux amd64/arm64、Windows amd64/arm64、Android 科元创组件包 meshlink-0.1.0.kyc
- CLI 版本号升级为 0.1.0，支持 -version
- 服务端管理界面：Web 管理（设备/网络/踢下线/账号设置/中英文切换/一次性登录密钥注册）

### 说明
- 对标 ZeroTier/EasyTier/Tailscale 的下一步路线：NAT 穿透增强、中心化 ACL、SD-WAN 选路、SD-LAN 子网代理自动化（见 ROADMAP.md）

## 0.0.1

从旧仓库基线重新开始小版本迭代（不做 1.0 正式版）。

### 新增
- CLI 增加 `-version` 参数（输出 `meshlink 0.0.1`）
- 新增 `CHANGELOG.md` / `CONTRIBUTING.md` / `ROADMAP.md` 文档体系
- 说明版本策略：0.0.1 起小版本迭代；当前支持 Linux / Windows / Android，苹果端与鸿蒙端后续

### 基线能力（继承自原项目）
- P2P UDP 打洞 + 中继回退、多信令入口、端到端加密（X25519 + AES-256-GCM）、IPv6 双栈、子网代理、.mlk 配置档案、Android App 与科元创组件
