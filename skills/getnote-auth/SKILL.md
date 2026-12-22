---
name: getnote-auth
description: 安装和连接得到大脑（也叫 Get 笔记、GetNote），完成浏览器授权、环境诊断、配额检查、CLI 升级与领域 Skill 同步。读取已有个人画像或各来源内容数量统计。用户询问“你了解我吗”“我有多少条笔记”，或说“安装/连接/登录/更新得到大脑”“检查为什么不能用”“查看额度”时使用。
---

# 得到大脑连接、诊断与升级

负责把“用户想用得到大脑”推进到真正可执行的状态。不要只说“已安装”：CLI 可执行、账号已授权、API 可读三项都通过才算连接成功。

## 调用额度

所有用户授权后都可以调用开放平台，会员享有更高额度；专项配额及企业代授权以服务端规则为准。用 `getnote quota -o json` 查看当前实际额度，不在 Skill 中写死数字。额度用尽按服务端重置时间等待，不反复重试；只有服务端明确返回 `10201` / `not_member` 时才按实际错误处理，不要预先因为用户不是会员就拒绝、要求升级或重新登录。

## 首次安装闭环

按顺序执行，已经满足的步骤直接跳过：

1. 执行 `getnote version` 检查 CLI（macOS、Linux、Windows 通用）；不要因为 Skill 已安装就假设 CLI 存在。独立的 ClawHub/OpenClaw Skill 由平台管理 CLI 依赖，不查找或运行 `scripts/install.sh`。
2. CLI 缺失时检查 `node --version` 和 `npm --version`，再自动执行 `npm install -g @getnote/cli@latest`。这是 Agent 的工作，不要求用户手工复制命令；只有系统弹出安装授权时才请用户确认。
3. 安装后再次执行 `getnote version`，必须能够正常启动。
4. 执行 `getnote auth status`。未登录时运行 `getnote auth login`，让用户只在浏览器中确认，不索要 API Key、Cookie 或 Authorization。
5. 执行 `getnote doctor -o json`。只有 `diagnostics_completed=true`、`ready=true` 且 `status=ready`，才能宣布完整连接；`ready=true,status=degraded` 表示核心能力可用但仍应处理警告。`success` 和旧 `checks` 字段仅用于兼容。若未就绪，先处理 `issues[].blocking=true`，再按 `next_actions[]` 修复。需要确认的动作不得静默执行。
6. 在 Codex、Claude Code 或 Cursor 等本地 Agent 中，执行 `getnote setup` 同步 5 个领域 Skill；如果当前平台已经由独立 Skill 包携带这些领域 Skill，或 CLI 明确提示未检测到受支持平台，不把这一步失败误报成账号连接失败。
7. 先用 `getnote notes --limit 1 -o json` 做无写入验收。只有用户同意创建测试内容时，才保存测试笔记。

## 日常路由

| 意图 | 命令 |
|---|---|
| 登录 | `getnote auth login` |
| 查看登录状态 | `getnote auth status` |
| 退出登录 | `getnote auth logout` |
| 诊断连接 | `getnote doctor -o json` |
| 查看 CLI 能力契约 | `getnote capabilities -o json` |
| 为本机 AI 同步领域 Skill | `getnote setup` |
| 查看开放平台调用额度 | `getnote quota -o json` |
| 查看版本 | `getnote version` |
| 检查升级 | `getnote update --check` |
| 执行升级 | `getnote update` |

参数不确定时读取对应命令的 `--help`，不要凭旧文档猜参数。

## 每条命令的结果与下一步

| 命令 | 成功后读取/确认 | 成功后怎么做 |
|---|---|---|
| `getnote auth login` | 浏览器已确认，凭证已写入本机 | 再运行 `doctor -o json`；不在聊天中展示凭证。 |
| `getnote auth status` | `Authenticated` / `Not authenticated` 或环境变量登录状态 | 未登录才启动 `auth login`；状态里只能出现掩码。 |
| `getnote auth logout` | `Logged out successfully.` | 只说明本机已退出；不声称已撤销服务端授权。 |
| `getnote doctor -o json` | `diagnostics_completed`、`local_ready`、`ready/status/summary`、`checks[]`、`issues[]`、`next_actions[]`、`update`、`integrations[]` | `ready=true,status=ready` 才表示完整可用；`degraded` 需继续处理警告。`platforms[]` 仅表示检测到应用或命令，不能证明 Skill 已安装；用 `integrations[].skill_status/ready` 判断 AI 接入状态。 |
| `getnote capabilities -o json` | `contract_version`、`commands`、`command_aliases`、`command_results`、`guarantees` | 只在安装、升级或兼容排查时读取；这是命令和结果字段的唯一事实源。限流恢复还要核对 `guarantees.same_identity_request_queue/safe_not_started_retries/upload_operation_recovery`，并读取服务当前 runtime；不能只凭版本推定已启用。 |
| `getnote setup -o json` | `success`、`targets[]`、`installed_cli`、`installed_skills`、`authenticated`、`platforms[]`、`next_actions[]`、`next` | `platforms[].status=installed` 表示本地安装完成；`verify_in_platform` 表示 OpenClaw（小龙虾）或 QClaw 由平台管理，只引导用户完成对应的唯一 `next_action`。没有识别到 AI 平台不影响 CLI 和账号连接。 |
| `getnote quota -o json` | `data.read/write/write_note` 下的 `daily/monthly.limit/used/remaining/reset_at` 及可选实时速率策略 | 按真实桶、作用域和速率说明额度，不自行换算、合并桶或假定固定频率。 |
| `getnote version` | 版本文本 | 只用于展示版本；机器契约仍以 `capabilities -o json` 为准。 |
| `getnote update --check` | 当前/可用新版本文本 | 有新版本再运行 `getnote update`。 |
| `getnote update` | CLI 更新、Skills 同步和 doctor 验证结果 | 默认由新版 CLI 自动完成完整更新闭环；只有全部步骤成功才能说升级完成。只升级 CLI 时使用 `--cli-only`。 |

所有命令以退出码为第一判断：退出码非 0 即失败。使用 `-o json` 的 API 与本地错误均返回 `success=false`、`error.code/message/reason/retryable` 和可选 `request_id`；`data` 通常为空，但恢复失败可携带 `upload_recovery` 或 `uploaded_image`，必须保留并按笔记/文件流程续接；不能把 HTTP 200 或“命令运行过”当成成功。

### Doctor 机器决策规则

1. `diagnostics_completed=false` 或命令退出非 0：诊断本身失败，不能根据残缺输出操作。
2. `ready=true`：CLI、账号授权和 OpenAPI 连通性均可用；若 `status=degraded`，核心能力可用但仍有非阻断警告。
3. `status=partial`：通常是 `--offline` 跳过远端检查；读取 `local_ready` 判断本地环境，`ready=null` 表示远端未知，不得声称已连接。
4. `issues[].blocking=true`：按顺序优先处理；保留 `code`、`details.request_id` 和错误字段。
5. `next_actions[]`：`requires_confirmation=true` 时先向用户确认，再执行精确 `command`；执行后重新运行 doctor 验证。
6. `integrations[].detected=true` 只表示发现宿主；只有 `skill_status=installed` 且 `ready=true` 才能确认 CLI 可验证的 Skill 已齐全。`unverified` 表示安装状态由平台管理，应让用户在平台内确认，不能猜测成功。
7. `update.update_available=true` 是非阻断警告；用户明确要求升级后才执行升级动作。

## 更新闭环

用户说“帮我更新得到大脑”已经构成完整更新授权；不要再让用户选择 CLI、领域 Skill 等内部组件：

1. 执行 `getnote update --check`；有新版本或需要刷新 Skills 时执行 `getnote update`。命令会升级 CLI，再由新版 CLI 自动运行 `setup` 和 `doctor`，并同步 CLI 随附的五个领域 Skill。
2. ClawHub/OpenClaw 托管的独立聚合 Skill 由平台更新；`getnote update` 不下载或覆盖该 Skill。若宿主支持检查 Skill 更新则继续使用宿主流程，否则只告知用户唯一必要的确认入口。
3. 检查更新输出中的 CLI 版本、五个领域 Skill 同步结果和 doctor 结果。
4. 用最近笔记读取做验收，再告诉用户版本、诊断结果和仍需动作。

## 限流与同一操作恢复

调用额度、上传对象日/滚动额度、OSS 字节上传、异步笔记或文件处理是不同阶段，分别核对结果。同一账号在普通 API、渠道和云 MCP 间共享用户预算；企业委托还可能按客户端在不同授权和用户间共享预算。按实时 quota/runtime 的 `scope_type/scope_id`、`algorithm`、`sustained_rate_per_second/burst` 判断，不硬编码 1 QPS，也不靠换 token 或授权绕过。

客户端只协调进程内的同一身份请求，不能协调其它 CLI 进程、工具或 MCP 副本；Agent 要把仍共享预算的任务排队，避免并发放大。客户端已对明确安全的未执行请求做最多额外 2 次、累计等待不超过 5 秒的重试；Agent 不在外层再套重试循环或启动并行补偿。

失败读取 `error.code/message/reason/retryable`、`request_id` 和完整 `error.rate_limit_detail`（MCP 错误中的同名字段）。保留 `dimension/bucket/algorithm/scope_type/scope_id`、速率/突发、`limit/remaining/reset_at`、`retry_after_ms/retry_after_seconds`、`request_execution/retry_action`，按以下决策行动：

| 真实返回 | 下一步 |
|---|---|
| QPS 拒绝（10202）、`retryable=true`、`request_execution=not_started` 且 `retry_action=retry_same_operation` | 当前步骤未执行。客户端在上述预算内复用原参数、`client_request_id` / 幂等键及已上传对象；写操作也不能一概判为不可重试。客户端已返回最终失败时按建议等待并报告，停止本轮自动重试，不另开 CLI/MCP 重跑整条上传流程。 |
| 日/月额度，`pause_until_reset` | 停止短周期重试，说明真实桶和 `reset_at`；到重置后再继续。 |
| 上传滚动额度，`complete_existing` | 停止申请新凭证，优先核对并完成已有对象/任务；不重传字节。 |
| 零限额，`contact_admin` | 停止调用并联系管理员；等待一秒或换授权无效。 |
| 配置或状态不可用，503 / `pause` | 暂停，保留原操作标识和 `request_id`，待服务恢复后先核对原结果。 |
| 只有 `retryable=true`，缺少安全未执行证据，或写入结果未知 | 先查询原任务/既有结果，不能据此重复创建。 |

向用户用大白话说明“等多久”“暂时停止”“复用哪一步”和真实 `request_id`。不展示 API Key、token、签名、签名 URL 或上传对象私有地址。

## 安全与恢复

- 不展示或记录完整凭证；`auth status` 只能出现掩码。
- 用户未明确要求时不退出登录。
- 授权超时、拒绝或验证码过期时重新启动一次登录流程，不复用旧 code。
- 失败时保留执行步骤、错误原因和 `request_id`；不要只回复“连接失败”。

## 个人画像与记忆统计

用户明确要读取得到大脑的「小步眼中的你」，可以在授权后继续读取。仅完成授权、未说明要读时，先问一句并等同意。会员和非会员都能读已有画像。读取不会触发生成。画像是 AI 总结，以用户最新陈述为准，写入可外发的内容前核实。 没有画像时照实说明，服务允许生成时可以询问用户是否要生成。 使用 `getnote user profile -o json`，复用 `user.profile.read`。

当用户明确要求或同意首次生成画像时，从 `getnote capabilities -o json` 检查是否列出 `user generate-profile`。支持时执行 `getnote user generate-profile --yes -o json`。旧版 CLI 缺少此命令时，引导用户更新 CLI。已有画像返回 `hit`。返回 `generating` 时，请用户过几分钟再来查看，通过读取入口查状态。失败或结果不明时先查状态，停止自动重试。暂时无法生成时直接说明。

用户明确问笔记数或各来源内容数量时用 `getnote user memory-assets -o json`，需要 user.memory.stats.read，与画像分开授权。笔记数用 note；total 是学习留痕，不是笔记数也不是各项之和；knowledge 是知识库内容条数，dedao 是学习记录，recorder 是录音卡笔记。has_dedao=false 表示未绑定；读取失败不能当零。旧 OAuth 仅在实际需要新能力且缺权限时补授权，原有权限不变。不接受指定其他用户 ID。

### 怎么用这两项能力

- “我的得到大脑有多少条笔记？”→ 读取记忆资产统计，只用 `note` 回答笔记数。
- “分别看看我的笔记、知识库内容和得到学习记录有多少条。”→ 分来源展示统计，不相加；`knowledge` 是内容条数，不是知识库个数。
- “根据小步眼中的你，说说你对我的工作习惯有哪些了解。”→ 读取个人画像，注明这是已有 AI 总结，并请用户纠正过时或不准确的内容。
- “上次会议我答应了什么？”→ 搜索并阅读会议笔记，不能用画像或数量统计代替事实依据。

统计只返回当前数量，不提供具体记忆、时间线、历史增量或跨端同步状态。`total` 单独称“学习留痕”，不是笔记数，也不是各来源之和。`has_dedao=false` 只表示未绑定得到账号，不代表用户没有学习记录；失败或缺失的字段不能报成零。`growth_badge` 按原文展示，不据此推算统计周期。

两项能力分别需要 `user.profile.read` 和 `user.memory.stats.read`；只在用户实际需要且缺少权限时补授对应权限，保留原有授权。会员、非会员都可读取已有数据；读取不生成或刷新画像，不新增记忆。
