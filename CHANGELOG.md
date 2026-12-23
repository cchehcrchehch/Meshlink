# Changelog

## 0.0.1

从旧仓库基线重新开始小版本迭代（不做 1.0 正式版）。

### 新增
- CLI 增加 `-version` 参数（输出 `meshlink 0.0.1`）
- 新增 `CHANGELOG.md` / `CONTRIBUTING.md` / `ROADMAP.md` 文档体系
- 说明版本策略：0.0.1 起小版本迭代；当前支持 Linux / Windows / Android，苹果端与鸿蒙端后续

### 基线能力（继承自原项目）
- P2P UDP 打洞 + 中继回退、多信令入口、端到端加密（X25519 + AES-256-GCM）、IPv6 双栈、子网代理、.mlk 配置档案、Android App 与科元创组件
