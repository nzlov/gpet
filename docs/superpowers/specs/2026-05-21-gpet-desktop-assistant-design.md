# gpet 桌面助手设计说明

## 1. 产品定位

gpet 是一个基于 GTK4 的透明桌面助手 / 桌面宠物。第一版目标是做成完整可交互的本地桌面宠物：能显示宠物、气泡和基础状态，能响应点击与拖动，能通过本地 MCP 兼容 HTTP 接口接收外部动作，并能把动作串行地转化为可见反馈。

第一版范围固定为：

- Linux 下使用 GTK4 单进程透明桌面助手。
- 只加载一个严格 GPet/Codex 兼容宠物包。
- 同一时间只运行一只宠物。
- 本地 MCP 兼容 HTTP 服务使用 Bearer Token。
- 所有动作进入同一个串行队列。

## 2. 架构边界

gpet 当前 Linux 主实现采用 GTK4 单进程应用架构。

Go 后端负责：

- 加载严格的 GPet/Codex 兼容宠物包。
- 维护运行时状态机。
- 维护串行动作 / 消息队列。
- 提供 MCP 兼容 HTTP 服务。
- 管理设置与持久化。

前端负责：

- 透明宠物窗口。
- 对话气泡。
- 右键菜单。
- 控制面板。
- 宠物视觉渲染。
- 点击、拖动等桌面交互。

后端决定宠物当前状态和动作顺序，前端只负责把状态渲染成桌面上的可交互表现。跨边界通信只通过运行时快照、运行时事件、控制命令和队列消息契约完成。

## 3. 宠物包契约

第一版只支持严格的 GPet/Codex 兼容宠物包。宠物包可以是目录或 zip，内部必须包含 `gpet.json` 和对应资源文件。zip 解包后的根目录视为宠物包根目录；如果 zip 顶层只有一个目录，则该目录可作为根目录。其他模糊结构不自动猜测。

### 3.1 目录布局

```text
pet-pack/
  gpet.json
  sprites/
    idle.png
    happy.png
    working.png
    error.png
    sleeping.png
  sounds/
    click.wav
  thumbnails/
    preview.png
```

第一版必需资源：

- `sprites.idle`
- `sprites.happy`
- `sprites.working`
- `sprites.error`

第一版可选资源：

- `sprites.sleeping`
- `sounds.click`
- `thumbnail`

所有资源路径必须是相对宠物包根目录的普通路径，不允许绝对路径、`..` 越界、空路径或指向目录。

### 3.2 Manifest 字段

`gpet.json` 使用 UTF-8 JSON。未知字段第一版直接忽略，但不能影响校验结果。

```json
{
  "schemaVersion": 1,
  "id": "codex-default",
  "name": "Codex Default",
  "author": "gpet",
  "version": "1.0.0",
  "size": {
    "width": 160,
    "height": 160
  },
  "sprites": {
    "idle": "sprites/idle.png",
    "happy": "sprites/happy.png",
    "working": "sprites/working.png",
    "error": "sprites/error.png",
    "sleeping": "sprites/sleeping.png"
  },
  "sounds": {
    "click": "sounds/click.wav"
  },
  "thumbnail": "thumbnails/preview.png"
}
```

字段规则：

- `schemaVersion`: 必须为数字 `1`。
- `id`: 必填，`[a-z0-9][a-z0-9._-]{1,62}[a-z0-9]`。
- `name`: 必填，1 到 64 个字符。
- `author`: 可选，最多 64 个字符，缺省为空字符串。
- `version`: 必填，语义化版本字符串，格式为 `MAJOR.MINOR.PATCH`。
- `size.width`: 必填，整数，范围 64 到 512。
- `size.height`: 必填，整数，范围 64 到 512。
- `sprites`: 必填对象，必须包含 `idle`、`happy`、`working`、`error`。
- `sounds`: 可选对象，第一版只识别 `click`。
- `thumbnail`: 可选资源路径。

图片资源第一版只接受 PNG。声音资源第一版只接受 WAV。实现如果遇到缺失必需资源、路径越界、格式错误或 JSON 无法解析，应拒绝加载整个宠物包，并返回可展示的中文错误。

## 4. MCP 兼容 HTTP 契约

本地 MCP HTTP 服务默认监听 `127.0.0.1:47321`。端口可以通过设置修改，范围为 1024 到 65535。第一版只绑定本机回环地址，不暴露局域网监听。

所有需要写入队列的接口必须使用 Bearer Token：

```http
Authorization: Bearer <token>
X-GPet-Source: codex
X-GPet-Request-ID: optional-client-id
```

认证规则：

- 缺少 `Authorization` 返回 `401`。
- Token 错误返回 `403`。
- 请求体格式错误返回 `400`。
- 动作不支持返回 `422`。
- 队列已关闭或运行时不可用返回 `503`。
- 成功入队返回 `202`。

`X-GPet-Source` 可选。缺省值为 `unknown`，最大 64 个字符，只允许字母、数字、点、下划线、短横线和斜线。`X-GPet-Request-ID` 可选；缺省由服务端生成。

### 4.1 端点

#### `GET /health`

无需认证。用于本地探活。

响应：

```json
{
  "ok": true,
  "app": "gpet",
  "version": "0.1.0"
}
```

#### `POST /mcp`

需要认证。使用 MCP JSON-RPC over HTTP。

第一版至少支持：

- `initialize`
- `notifications/initialized`
- `tools/list`
- `tools/call`

`tools/call` 里暴露的工具包括：

- `say`
- `task.start`
- `task.progress`
- `task.done`
- `task.error`
- `emotion.set`
- `state.get`

`say` 调用示例：

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "say",
    "arguments": {
      "text": "开始处理任务",
      "emotion": "working",
      "durationMs": 3000
    }
  }
}
```

响应结果由 MCP `tools/call` result 返回；写动作成功时需要包含 `accepted`、`requestId` 和 `queuedAt`，`state.get` 则返回当前运行时快照。

### 4.2 动作与 Payload

第一版只支持以下动作：

- `say`: 展示文字气泡，可选改变表情。
- `task.start`: 进入任务中状态。
- `task.progress`: 更新任务展示文本。
- `task.done`: 展示完成反馈，然后回到空闲状态。
- `task.error`: 展示错误反馈，然后回到错误短暂状态。
- `emotion.set`: 短暂切换基础情绪。

`say` payload：

```json
{
  "text": "string, 1 到 240 个字符",
  "emotion": "neutral|happy|working|error|sleeping，可选",
  "durationMs": "整数，可选，范围 1000 到 30000，默认 4000"
}
```

`task.start` payload：

```json
{
  "label": "string, 1 到 120 个字符",
  "text": "string, 可选，最多 240 个字符"
}
```

`task.progress` payload：

```json
{
  "label": "string, 可选，最多 120 个字符",
  "text": "string, 可选，最多 240 个字符"
}
```

`task.done` payload：

```json
{
  "text": "string, 可选，最多 240 个字符，默认 任务完成"
}
```

`task.error` payload：

```json
{
  "text": "string, 1 到 240 个字符"
}
```

`emotion.set` payload：

```json
{
  "emotion": "neutral|happy|working|error|sleeping",
  "durationMs": "整数，可选，范围 1000 到 30000，默认 3000"
}
```

### 4.3 队列消息

HTTP 层提交给运行时的队列消息固定为：

```json
{
  "id": "服务端生成的队列消息 ID",
  "requestId": "客户端传入或服务端生成的请求 ID",
  "source": "codex",
  "kind": "external",
  "action": "say",
  "payload": {},
  "receivedAt": "2026-05-21T12:00:00Z"
}
```

队列契约：

- 队列按 `receivedAt` 入队顺序串行消费。
- HTTP 成功只表示已入队，不表示动作已执行完成。
- 队列容量第一版固定为 128；满队列返回 `503`。
- `requestId` 在运行时事件和任务状态中原样保留，方便外部关联。

## 5. 运行时状态机与 UI 事件契约

运行时状态机是后端唯一状态来源。前端不能自行推断任务状态，只能根据快照和事件渲染。

### 5.1 状态枚举

宠物主状态：

- `loading`: 正在加载设置或宠物包。
- `idle`: 空闲。
- `speaking`: 正在展示气泡。
- `working`: 有进行中的任务。
- `error`: 刚发生错误或任务失败。
- `sleeping`: 空闲定时行为进入睡眠表现。

情绪枚举：

- `neutral`
- `happy`
- `working`
- `error`
- `sleeping`

任务状态：

- `none`
- `running`
- `done`
- `error`

### 5.2 状态转换

- 启动成功加载宠物包后，从 `loading` 进入 `idle`。
- `say` 进入 `speaking`，气泡到期后回到进入前状态；若进入前无任务，则回到 `idle`。
- `task.start` 进入 `working`，任务状态为 `running`。
- `task.progress` 只更新任务文本，不改变主状态。
- `task.done` 进入 `speaking` 和 `happy`，气泡到期后任务状态清为 `none`，主状态回到 `idle`。
- `task.error` 进入 `error`，气泡到期后任务状态清为 `none`，主状态回到 `idle`。
- `emotion.set` 只在指定时长内覆盖情绪，不改变任务状态。
- 用户点击宠物触发本地 `ui.click` 队列消息；空闲时展示短气泡和 `happy` 情绪，工作中不改变任务状态。
- 用户拖动宠物不入动作队列；拖动结束只更新窗口位置设置。

### 5.3 后端到前端事件

后端向桌面 UI 发送运行时快照事件：

```json
{
  "type": "runtime.snapshot",
  "sequence": 1,
  "state": "idle",
  "emotion": "neutral",
  "sprite": "idle",
  "task": {
    "status": "none",
    "label": "",
    "requestId": ""
  },
  "bubble": {
    "visible": false,
    "text": "",
    "expiresAt": ""
  },
  "queueDepth": 0
}
```

事件规则：

- `sequence` 从 1 递增，前端收到较旧序号时丢弃。
- 每次主状态、情绪、任务、气泡或队列深度变化都发送完整快照。
- `sprite` 必须是 manifest 中存在的资源键；如果可选资源缺失，则回退到 `idle`。

### 5.4 前端到后端命令

前端只允许调用以下控制命令：

- `ui.click`: 用户点击宠物。
- `ui.dragEnd`: 用户完成拖动，payload 包含窗口左上角坐标。
- `ui.openControlPanel`: 打开控制面板。
- `settings.update`: 保存控制面板设置。
- `petPack.select`: 选择并加载新的宠物包路径。

实现时可以映射为 GTK4 宿主回调、窗口控制命令或其他 UI 绑定方式，但语义必须保持上述命令边界。

## 6. 桌面 UI 验收行为

主窗口验收：

- 背景透明，非宠物像素不应显示实体窗口背景。
- 无系统标题栏和边框。
- 默认置顶。
- 宠物可拖动，释放后位置持久化。
- 重启后恢复最后一次窗口位置；如果位置超出当前屏幕，回到主屏幕可见区域。
- 宠物尺寸使用 manifest 的 `size`，第一版不提供运行时缩放。

宠物表现验收：

- `idle`、`happy`、`working`、`error` 四种必需表现可见。
- 气泡显示在宠物上方或侧上方，不遮挡宠物主体超过 50%。
- 气泡文本最多显示 240 个字符，长文本换行，不溢出窗口。
- 工作中状态必须有可见任务标签或任务文本。
- 错误状态必须有可见错误反馈。

交互验收：

- 左键点击空闲宠物会展示短反馈。
- 拖动时不触发点击反馈。
- 右键菜单至少包含“打开控制面板”“重新加载宠物包”“退出”。
- 控制面板至少能查看当前宠物包、HTTP 端口、Token 状态、队列深度和当前状态。
- 控制面板修改设置后能保存并在重启后生效。

托盘验收：

- 托盘存在时提供打开控制面板和退出入口。
- 如果当前平台托盘不可用，右键菜单必须仍然提供完整入口；第一版允许记录平台限制，但不能让应用无法控制或退出。

## 7. 设置与持久化契约

设置文件使用 JSON，存放在当前用户配置目录下的 `gpet/settings.json`。具体用户配置目录使用 Go 标准库获取，不能写入项目目录作为运行时配置。

默认设置：

```json
{
  "schemaVersion": 1,
  "petPackPath": "",
  "window": {
    "x": 100,
    "y": 100
  },
  "http": {
    "host": "127.0.0.1",
    "port": 47321,
    "token": ""
  },
  "ui": {
    "alwaysOnTop": true,
    "showTray": true
  }
}
```

字段规则：

- `schemaVersion` 第一版必须为 `1`。
- `petPackPath` 为空时使用内置默认宠物包；第一版实现必须提供一个可运行的默认包。
- `window.x` 和 `window.y` 为整数屏幕坐标。
- `http.host` 第一版固定为 `127.0.0.1`，设置界面不提供修改。
- `http.port` 默认 `47321`，范围 1024 到 65535。
- `http.token` 首次启动为空时自动生成。
- `ui.alwaysOnTop` 默认 `true`。
- `ui.showTray` 默认 `true`。

Token 策略：

- 首次启动生成 32 字节随机值，保存为 URL-safe base64 字符串。
- Token 只保存在本机设置文件中。
- 控制面板默认只显示 Token 是否已配置，不直接明文展示。
- 用户可以在控制面板执行“复制 Token”和“重新生成 Token”。
- 重新生成 Token 后，旧 Token 立即失效。
- 日志、错误消息和运行时事件不得输出完整 Token。

持久化规则：

- 设置保存必须使用原子写入，避免半写文件。
- 设置解析失败时保留原文件，不覆盖；应用使用默认设置启动，并在控制面板显示错误。
- 宠物包加载失败不清空 `petPackPath`，只回退到内置默认宠物包并显示错误。

## 8. 第一版不做

第一版不包含：

- 外部插件系统。
- 复杂 AI 决策。
- 长期记忆。
- 多只宠物同时运行。
- 广泛宠物格式兼容。
- 宠物包市场。
- 云同步。
- 插件运行时。

这些能力会显著扩大边界，先不进入第一版实现范围。

## 9. 测试与验证

后端优先补 Go 单元测试：

- manifest 校验，包括必填字段、路径越界、缺失资源和格式限制。
- Bearer Token 认证，包括缺失、错误和正确 Token。
- HTTP 请求到队列消息的映射。
- 队列容量、顺序和关闭行为。
- 运行时状态转换。
- 设置默认值、Token 生成和原子保存。

前端在可行时补组件或交互测试：

- 气泡渲染、换行和隐藏。
- 右键菜单入口。
- 控制面板字段展示。
- 运行时快照事件去旧序号处理。
- 点击和拖动互斥。

集成层需要做 GTK4 构建与运行烟测，重点验证透明窗口、无边框、置顶、拖动、位置记忆、托盘和右键菜单在当前桌面环境下是否可用。

## 10. 验收标准

第一版完成时必须满足：

- 未配置外部宠物包时，应用能使用内置默认宠物包启动并显示宠物。
- 指定有效宠物包目录或 zip 后，manifest 校验通过并使用该资源渲染。
- 指定无效宠物包时，应用显示中文错误并回退到默认宠物包。
- `GET /health` 无需 Token 返回成功。
- `POST /mcp` 上的 `tools/call` 使用正确 Token 能成功驱动宠物状态变化。
- 错误 Token 不能入队。
- 多个 HTTP 动作按提交顺序串行执行。
- `state.get` 能返回当前状态、任务、气泡和队列深度。
- 用户点击、拖动、右键菜单、控制面板和退出入口可用。
- 窗口位置、端口、Token 和宠物包路径能跨重启保留。
- 日志和 UI 不泄露完整 Token。
- 第一版不出现多宠物、市场、云同步、插件运行时或宽松格式兼容入口。

## 11. 实现任务拆分

建议按边界顺序实现，跨边界契约变化必须先更新本设计文档：

1. Pet Pack：实现 `gpet.json` 解析、路径校验、资源存在性校验和默认宠物包加载；验证 manifest 单元测试全部通过。
2. Settings/Persistence：实现默认设置、用户配置目录、Token 生成、原子保存和设置加载失败处理；验证设置测试全部通过。
3. Runtime/Queue：实现队列消息、容量限制、串行消费、状态机和运行时快照事件；验证状态转换和队列顺序测试全部通过。
4. MCP HTTP：实现 `/health`、`POST /mcp`、Bearer Token 认证、MCP `initialize/tools/list/tools/call` 和请求到队列映射；验证 HTTP handler 测试全部通过。
5. Desktop UI：实现透明宠物窗口、渲染、气泡、点击、拖动、右键菜单、控制面板和托盘入口；验证前端交互测试和手工桌面烟测通过。
6. 集成验收：运行 GTK4 默认构建路径并按第 10 节逐项检查；平台限制必须记录为已知风险，不得吞掉核心控制入口。
