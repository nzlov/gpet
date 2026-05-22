# gpet

`gpet` 当前的 Linux 主实现是 GTK4 桌面宠物宿主。

## 当前状态

- 默认 Linux 构建入口是 `cmd/gpet-gtk4`
- 后端复用 `internal/runtime`、`internal/settings`、`internal/mcphttp`、`internal/petpack`
- Linux 托盘通过独立的 `cmd/gpet-tray-helper` 进程承载 GTK3/Ayatana 依赖，避免与 GTK4 主进程混用
- 根入口 `go build .` 与 `cmd/gpet-gtk4` 现在都走同一个 GTK4 宿主实现

## 构建

```bash
task build:linux
```

如果本机没有 `task`：

```bash
CGO_ENABLED=1 go build -o bin/gpet ./cmd/gpet-gtk4
```

## 运行验证

```bash
GPET_DIAG=1 ./bin/gpet
```

诊断模式会输出当前宠物包、MCP 地址、窗口启动状态，以及托盘辅助进程是否正常拉起。

## 配置

- 配置文件默认保存在 `$HOME/.config/gpet/settings.json`
- 首次启动会自动创建默认配置并生成 token
- 启动时会自动加载该文件
- 在设置窗口里保存后的宠物包路径、窗口位置、端口、token 和置顶选项会写回该文件，并在下次启动时自动恢复

## MCP HTTP

- 默认 MCP HTTP 地址来自配置里的 `http.host` 和 `http.port`
- 认证方式是 `Authorization: Bearer <token>`
- 当前服务入口是 `POST /mcp`
- 支持最小 MCP 工具面：`initialize`、`notifications/initialized`、`tools/list`、`tools/call`
- `tools/call` 当前暴露的工具包括：`say`、`task.start`、`task.progress`、`task.done`、`task.error`、`emotion.set`、`state.get`

当前默认仓库路径已经不再依赖 Wails、Vite 或前端 bindings 生成链路。
