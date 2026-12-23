# 参与开发 / 继续编写要求

1. **版本规则**：从 `0.0.1` 起小版本迭代（0.0.1 → 0.0.2 → … → 0.x），禁止发布 1.0 正式版。
2. **开发流程**：本地改代码 → 服务器/测试机做 `go test ./...`、真实组网测试 → 提交并推送 Gitee 与 GitHub 两个仓库，再打 tag（如 `v0.0.1`）。
3. **提交规范**：`迭代 x.y.z：简述改动`；每个版本必须更新 `CHANGELOG.md`。
4. **目录约定**：核心在 `internal/`，CLI 在 `cmd/meshlink/`，Android 在 `android/` 与 `mobile/`，内嵌组件在 `component/`，部署脚本在 `deploy/`。
5. **平台范围**：当前迭代 Linux（amd64/arm64）、Windows（amd64/arm64）、Android；苹果系与鸿蒙暂缓，后续版本补。
6. **依赖**：仅 Go 标准库，编译需 Go 1.22+；交叉编译示例见 README。
7. **测试**：提交前运行 `go vet ./...` 与 `go test ./...`。
