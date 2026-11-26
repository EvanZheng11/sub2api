# 转发 Agent 会话 ID

在 sub2api 的目标供应账号上打开「转发 Agent 会话 ID」。网关将客户端标识按入站 API Key 隔离，再向供应端发送 `X-Session-ID`；供应端看到的不是客户端的原值。

## dsh / deepseek-acp

deepseek-acp 0.13.0（DeepSeek Harness 0.2.2-rc.5）使用自定义 Anthropic Messages 提供商时，默认不会在模型请求中携带 ACP 会话标识。要启用，在**启动 dsh 的客户端机器**上进行以下设置：

1. 把 ACP 客户端原先的 `deepseek-acp` 启动命令改成此目录下 `deepseek-acp-sub2api` 的绝对路径。原有参数、模型、提供商配置和密钥保持不变。启动器依赖 Bash、Node.js，以及 `PATH` 中原来的 `deepseek-acp`。
2. 在该 ACP 启动项的环境变量里，将 `SUB2API_BASE_URL` 设为 dsh 提供商中配置的完整 `baseURL`（协议、主机、端口、路径均须相同，末尾 `/` 可省略）。这是客户端**发往 sub2api** 的地址，不是 sub2api 账号中配置的 Gemini 供应端地址。
3. 重新启动 dsh 的 ACP 进程。启动器在 `DEEPSEEK_ACP_PLUGINS` 已有列表后追加本目录的 `forward-session.mjs`。插件只对匹配的地址，将本次模型请求所属的会话写入标准 `X-Session-ID`。同一进程可以并发处理不同会话。

也可以在已有 `DEEPSEEK_ACP_PLUGINS` 数组中追加 `{"name":"/absolute/path/forward-session.mjs","config":{"baseURL":"https://your-sub2api.example/v1"}}`，直接运行原来的 `deepseek-acp`。两种方法只需选一种。无需为这个适配器替换现有网关 `59e9a5f3d`；新版另外识别 dsh 原生 DeepSeek 发送器的 `X-DeepSeek-Harness-Session-Id`。

## 其他客户端

| 客户端 | 配置或识别方式 |
| --- | --- |
| OpenCode ACP | 优先取 `X-OpenCode-Session-Id`；Responses 的原生会话头缺失时，可使用已识别的 ACP `ses_…` 正文信号。 |
| Codex CLI | 优先取 `thread-id`；新版在 HTTP Responses 转换前也可识别 Codex 的 `client_metadata.thread_id`。不使用逐轮变化的 turn ID。 |
| Pi | 自定义 Messages 提供商上，设置 `compat.sendSessionAffinityHeaders: true`；自定义 Chat Completions 上还可设置 `compat.sessionAffinityFormat: "openai"`。OpenAI Responses 优先使用显式会话头；当中间层未保留该头时，Pi 的默认 UUID 会话键可从原始 `prompt_cache_key` 恢复。自定义非 UUID 会话名需要显式头；如果父子任务主动共享同一个缓存键，也需要独立的显式头才能区分。 |
| 其他 Agent | 支持 `X-Session-ID`、`X-Session-Affinity`、`X-Conversation-ID`、`session-id`、`session_id`、`conversation_id` 等明确的会话字段；Claude Code 的原生头和 Messages 元数据也可识别。 |

验证时用同一聊天说两轮，再新开聊天发一轮。Gemini App2API 应记录 `sessionSource: x-session-id`，前两轮属于一个固定路由，第三轮属于另一个。没有稳定标识的请求继续正常转发；不要把请求 ID、静态全局值或消息内容当作聊天 ID。如果中间还有另一层网关，也需要保留会话头。
