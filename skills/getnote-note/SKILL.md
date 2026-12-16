---
name: getnote-note
description: 使用得到大脑保存文字、链接、图片和长笔记，按录音台、录音卡或耳机来源查找笔记，查看笔记详情、原文、录音转写、附件、时间线、标记、发芽报告、快捷笔记和会议待办，并安全更新、删除或分享笔记。标记、发芽与时间线分别读取。
---

# 得到大脑笔记

通过官方 `getnote` CLI 完成真实操作。不要自己拼 OpenAPI 请求、ID 或笔记链接；机器调用优先使用 `-o json`，以退出码和下述结果契约判断结果。

## 来源、类型与读取完整性

先看当前命令帮助是否支持 `--include`。需要辨别来源或检查读取是否完整时，可在 `getnote notes` 或 `getnote note <id>` 后加 `--include classification,read_status -o json`，也可单选其中一项。旧版 CLI 省略该参数。翻页保留原条件、页大小和字段选择，原样传回 `pagination.next_cursor`，旧响应使用 `cursor`。当 `total_scope=legacy_home` 时，`total` 是首页总数，不能当作符合筛选的笔记数。

按来源和类型筛选时，优先使用每条笔记的 `classification.source` 和 `classification.note_type`，中文名称仅用于展示。旧版 `source` 仍可能返回 `vendor_moan`（录音台）或 `earclip`（耳机），与 `recording_station`、`earphones` 分别等价。分类缺失时保留原字段，不能据此断定笔记没有设备来源。`applied_filters` 描述整次查询生效的筛选条件。`partial=true` 时根据 `warnings` 说明哪些数据未能取得，不能当成确实为空。

## 大结果按需读取

先核对命令帮助和真实响应的 `response.compact.v1`。列表、搜索和批量读取可显式使用 `--response-mode compact`；省略参数的旧调用保持原样。服务未支持或超出预算时明确报错，不去掉 compact 重试。

- 模糊问题先 `getnote search '<问题>' --response-mode compact --max-snippet-chars 400 -o json`；指定知识库时保留 `--kb`，不要扩大搜索范围。
- 需要列候选时才调用 `getnote notes --response-mode compact --page-size 10 -o json`，带上真实时间、来源等条件。需要后续页时沿返回的 cursor 逐页读取并保留条件；compact 不与 `--all` 合用。若提示缩小页大小，保留筛选、移除旧 cursor/page 重新开始并按 ID 去重。
- 只批读相关笔记：`getnote notes batch '<真实ID1>' '<真实ID2>' --response-mode compact --max-total-chars 8000 -o json`。`deferred_budget` / `pending_ids` 表示仍未读；改用 `note outline`、`note section` 按需核实，不提高预算或反复批读同一长文。
- 列表 preview、搜索 snippet 和工具保存结果的预览都不是全文。遇到 persisted-output / 截断提示必须说明未读完；不能仅凭预览判断“没有相关内容”。原 `note` 详情及其他旧命令保持兼容，但不要用无界全文绕过 compact 错误。


## 统一结果判定

所有 API 命令的 JSON 结果先看下面这层结构，再读取每条命令规定的 `data` 字段：

```json
{
  "success": true,
  "data": {},
  "request_id": "可选"
}
```

失败结果为 `success=false` 或命令退出码非 0，读取 `error.code`、`error.message`、`error.reason`、`error.retryable`、`error.rate_limit_detail`、可选 `request_id` 及 `data.upload_recovery/uploaded_image`。HTTP 成功、上传完成、出现任务 ID 或拿到空笔记链接，都不能替代最终成功结果。

## 意图路由

| 意图 | 命令入口 |
|---|---|
| 保存文字、链接或本地图片 | `getnote save` |
| 图片运行策略、凭证与原申请状态 | `getnote image-config`、`getnote image-token <extension>`、`getnote image-operation <operation_id>` |
| 查询异步保存任务 | `getnote task` |
| 查看最近笔记 | `getnote notes` |
| 按预算读取少量个人笔记正文/原文 | `getnote notes batch` |
| 查看详情或字段 | `getnote note` |
| 长会议/长笔记定向阅读 | `getnote note outline` → `getnote note section` |
| 引用/链接/文字原文 | `getnote note original` |
| 录音、会议或课堂转写 | `getnote note transcript` |
| 图片、音频和文件附件 | `getnote note attachments` |
| 录音或会议时间线 | `getnote note timeline` |
| 总结中的章节时间线 | `getnote note chapters` |
| 录音笔记标记（独立数据） | `getnote marks <note_id>` |
| 按月列出发芽报告 | `getnote sprouts <YYYY-MM>` |
| 读取发芽报告原文 | `getnote sprout <id>` |
| 录音快捷笔记 | `gnote note quick`，旧版回退 `getnote note quick-note` |
| 会议总结中的派生待办 | `getnote note todos` |
| 修改笔记 | `getnote note update` |
| 删除笔记 | `getnote note delete` |
| 公开分享 | `getnote note share` |

不确定参数时先运行目标命令 `--help`。

## 录音台、录音卡与耳机来源定位

设备来源与笔记类型是两个独立条件。用户明确说“录音台”“AI录音台”“墨案/MOAN录音台”时使用 `--source recording_station`；“录音卡”“GetSeed录音卡”使用 `--source getseed`，耳机使用 `--source earphones`。旧参数 `vendor_moan` 和 `earclip` 分别对应录音台和耳机，仍可原样传入。个人授权无需登记 SN。查设备全部笔记时只限定来源，不额外加 `--note-type audio` 或 `meeting`，避免漏掉其他实际类型；录音卡长录音和闪念也由同一个 getseed 来源覆盖。用户明确只要长录音/闪念时，才分别叠加 `recorder_audio` / `recorder_flash_audio`。

```bash
getnote notes --source recording_station --page-size 20 --all -o json
getnote notes --source getseed --page-size 20 --all -o json
```

“昨天/上周的录音台笔记”同时保留对应 `--created-from/to`，按用户时区换算为 RFC3339，from 包含、to 不包含；明确修改时间才改用 edited 或 record-updated。翻页始终保留 source、时间、知识库等原条件，核对 `applied_filters.source` 和每条笔记的 `source`，按真实游标继续并按字符串 note_id 去重。仅在遍历结束、没有未解决的 partial/warnings 或错误时，才能说当前授权范围已遍历；旧 total 不是设备范围的总条数。

结果只涵盖已经同步成笔记且当前账号有权读取的主笔记，不代表设备端未同步、尚未形成笔记的全部会议记录。空结果不能改查其他来源后声称完成，不能用“AI录音台”标签或标题猜来源。只说“录音笔记”而未限定设备时不加 vendor_moan/getseed；按已知录音模式核对真实类型，模式不明时保留不同类型候选并说明范围。

来源内有正文主题时，先在该来源和时间范围列出候选，再按需读取目标正文核实；`search` 不提供设备来源筛选，不能把全局 Top-K 后过滤当作该设备完整搜索。录音台/录音卡转写使用 `getnote note transcript '<note_id>' -o json`，不把 AI 总结、preview 或缺失转写当作原文。

## 来源筛选、轻量定位与原文

列表接口只返回定位信息，再用详情接口读取完整笔记。`display_title` 是展示标题，不覆盖原始 `title`；引用笔记空标题很正常。`preview` 是带来源和截断标记的定位片段，不是全文。

```bash
getnote notes --source dedao --note-type ref --page-size 20 -o json
getnote note '<note_id>' -o json
getnote note original '<note_id>' -o json
```

| note_type | 原文字段 | content 的语义 |
|---|---|---|
| ref | ref_content | 用户评论，不是引用原文 |
| plain_text | content | 用户正文 |
| link | web_page.content | 通常是摘要 |
| audio / local_audio / meeting / recorder_audio / recorder_flash_audio / class_audio / internal_record | audio.original | 通常是摘要 |

录音按真实类型选择：即时录音/普通录音用 `--note-type audio`，上传的音频文件用 `local_audio`，自己录制的课堂笔记用 `class_audio`，会议录音用 `meeting`，系统内录用 `internal_record`，录音卡长录音/闪念分别用 `recorder_audio` / `recorder_flash_audio`。这些类型与得到课程引用不同；用户未限定平台时不加 `--source dedao` 或课程筛选。只说“录音”且模式不明时保留候选并说明类型，不能把上传音频当即时录音。

```bash
getnote notes --note-type audio --all -o json
getnote notes --note-type local_audio --all -o json
```

`original` 只按真实类型读取上述字段，并返回 `original_source`；原文缺失或类型不支持会报错，不能把评论或定位片段补成原文。列表中的 `content_state` 会标明正文被省略；详情接口返回完整正文和元数据。用 `metadata_state.reference/topics` 区分完整、部分、不可用的元数据；缺失的作者、书 ID、来源 URL 不猜测补写。

列表、详情和知识库笔记里的 `generation_status` 表示 AI 生成进度：只有 `completed` 才是最终内容；`generating`、`attachment_processing`、`initializing` 时正文可能为空或只有一半，先告诉用户“还在生成”，过一会儿再用 `getnote note '<note_id>' -o json` 读详情；`failed` 说明生成失败，不把残缺正文当结果；`unknown` 或未知新值原样说明。字段缺失是旧服务端，不等于 completed，按原有方式读取即可。

得到课程无需知识库：已知课程名/老师时先按搜索 Skill 执行 `getnote references list --source dedao --resource-type course --query '<课程名>' --all -o json`，再用真实课程容器身份筛选；author 精确匹配老师，query 可显式 prefix。同名版本先消歧，topics=[] 不阻断；不要求用户提供内部 ID。

```bash
getnote notes --source dedao --course-type '<course_type>' --course-id '<course_id>' --note-type ref --all -o json
```

课程容器身份是 course_type+course_id；当前66，不能用课节65的 resource_id 代替。课程筛选包含课程直接引用和所属课节，增量 reference.course 不改旧 resource_id。首版 course+topic_id 不支持，不用个人笔记冒充知识库交集。新能力缺失时报告不支持，不删除筛选继续查询。

可以用课节 ID 或得到课节链接查询引用笔记。

```bash
getnote notes --source dedao --note-type ref --reference-type course_article --reference-id '<reference.resource_id>' --all -o json
# 没有课节 ID 时可传 reference.article.url 中的得到课节链接
getnote notes --source dedao --note-type ref --article-url '<reference.article.url>' --all -o json
```

平台值取 `reference.source`，资源类型取 `reference.resource_type`，不要用标签或内部 ptype 猜枚举。`--reference-id` 必须同时传 `--source` 和 `--reference-type`。课程筛选再加课节 ID 时取交集。resource_id、course_id、original_note_id、书 ID 与笔记 ID 是不同身份，全程用返回的字符串。同篇文稿的不同笔记 ID 仍是不同划线。

`--article-url` 只接受得到课节链接和跳转到课节的得到官方短链。保留链接中的参数，由服务端解析课节 ID。课程主页和站外链接会报参数错误。请勿用笔记列表判断站外链接是否保存过。

创建、正文编辑、记录更新是三个独立时间轴。按需使用 `--created-from/to`、`--edited-from/to`、`--record-updated-from/to`，值必须为带时区 RFC3339；区间 from 包含、to 不包含。不得把 `updated_at` 当正文编辑时间。“今天/上周”按用户当前日期和时区换算边界；保存时间不是文章发布日期，不把“最近”擅自解释成固定一个月。用户同时限定课程/知识库时保留这些条件。

新参数需要服务端对应 `meta.capabilities` 且 `applied_filters` 与请求一致；不支持时停止该查询并说明升级服务/客户端的需要，不自动移除筛选。全量按知识库参考中的分页规则验收；只拿一页或一次语义搜索，不能说“全部找到”。

分页结束与来源完整性分别判断：`partial=true`、`warnings`、候选 `metadata_state=partial` 仍须说明。特别是 `course_directory_no_lessons` 表示课程目录缺少课节，即使 `has_more=false` 或 `traversal.completed=true` 也不能保证找全老师的所有课程；保留已找到的真实结果和缺口，不通过删除筛选或重复同一请求消除警告。

## 有预算的批量正文读取

不超过20个已定位个人笔记用 `getnote notes batch '<note_id_1>' '<note_id_2>' --fields original -o json`。默认 fields=content,ref_content,reference；original 显式选择，引用原文来自 ref_content，个人评论来自 content。默认32000个Unicode码点，--max-total-chars 可设1..64000，服务端另有1MiB上限；不是给旧单条详情加截断。

退出码0和 success=true 只代表批量调用成功：逐条检查 status=ok/unavailable/failed/deferred_budget、content_state、partial、pending_ids。成功项正文完整，deferred_budget 整条待读，不能把 omitted 当空正文；未知未来状态原样保留并说明未确认。未读长文先用 `getnote note outline '<真实note_id>' -o json` 定位，再用 section 按需补读，不自动并发20次单条请求。不存在与无权统一 unavailable，不判断对象是否存在；首版不批量读知识库共享笔记，不绕过原单条权限。

参数错误读取 field/supported_values；限流保留完整 `error.rate_limit_detail`，按连接与额度指南（CLI 的 `getnote-auth` / 独立 Skill 的 `references/auth.md`）中的“限流与同一操作恢复”处理。只有明确未执行且允许重试的同一步骤由客户端有界重试；Agent 不叠加循环或并发重试。

## 长笔记按需读取

先核验 `getnote note outline --help`、`getnote note section --help` 和真实响应 `meta.capabilities` 中的 `note.progressive_read.v1`。只有测试环境先通过不代表生产已经支持；不支持或接口失败时说明原因，不自动改为整篇拉取。

```bash
getnote note outline '<真实note_id>' -o json
getnote note section '<真实note_id>' --keyword '绩效|晋升' -o json
getnote note section '<真实note_id>' --offset '<上次返回的offset>' --limit 8000 --version '<上次返回的version>' -o json
```

返回 `data.id/text/total/version/offset_unit`；text 是有界目录/节选及后续读取指引。offset 单位为 UTF-16，必须原样使用，不能按汉字数、Python 字符数或字节数计算。普通读取默认最多8000单元；关键词不传 limit 搜索到文末，传 limit 仅搜索指定窗口，窗口无命中不会回退前文。版本变化先重新取目录；末尾停止，不能无限重读。不要把录音 AI 总结说成转写原话、把引用评论说成原文，或把节选说成全文。旧 `note`、`original`、`transcript` 的完整读取仍保留，用于用户明确要求导出或完整取回内容。

职场场景：用户说“帮我准备和领导谈晋升”，先按线索定位其个人复盘/会议笔记，取目录，再查“成果|晋升|反馈”的原话，回答时注明实际读取范围。用户只想讨论一般职场问题时，不擅自遍历个人笔记；个人数据须已有授权。固定合作知识库的免授权权益不是这套个人读取 API，不能用本地命令绕过权限。

## 保存流程

### 文字与长文

1. 保留用户原意，不擅自扩写；未指定时不添加知识库、父笔记、标签或公开分享。
2. 短文本可作为参数传入。长文本、Markdown、含复杂引号或换行的内容必须使用 `--content-file` 或 `--stdin`，避免截断和转义损坏。
3. 重试同一次创建时复用同一个 `--idempotency-key`。
4. 只有命令退出码为 0，且最终结构中存在非空字符串 `data.note.note_id`、`data.note.title`、`data.note.note_url`，才回复保存成功。

### 链接

1. 以 `http://` 或 `https://` 开头且用户表达保存意图时按链接保存，不当作普通文字。
2. CLI 会轮询异步任务。处理中可以告诉用户“正在抓取并生成笔记”，但不能提前给出成功结论。
3. 最终成功必须满足文字保存的三项字段，并且 `data.note` 已能读取；不要自行拼接链接。

### 图片

1. 使用本轮用户明确给出的本地图片路径，不把文件名保存成文字，也不带上历史图片。
2. CLI 会校验真实文件格式、上传图片并轮询识别任务。
3. 只有最终笔记详情返回有效 `note_id/title/note_url` 才算成功；“图片已上传”不是“笔记已生成”。

图片凭证与恢复先读 `getnote image-config -o json` 的 `data.runtime`：`governance_enabled`、`upload_quota_enforced`、`rolling_limit/rolling_window_seconds`、`operation_replay`、`idempotency_header`、`operation_status_endpoint`、`dedup_retention_seconds/recovery_deadline`。仅服务声明支持恢复时，才用 `getnote image-token <extension> --operation-id <原操作标识> -o json`；不要向旧服务或治理关闭的服务强塞凭证 `Idempotency-Key`。凭证操作 ID 与保存笔记的 `--idempotency-key` 分开保留。

- 签发断流或 `data.upload_recovery` 出现时，读取其 `kind/operation_id/state/retry_action/retryable`；`query_original_operation` 要求用原 ID 执行 `getnote image-operation <operation_id> -o json`，不是重新申请。将含凭证的结果写入权限 0600 的受控文件供机器读取，不回显聊天。
- 状态结果保留 `operation_id/upload_id/state/resume_until`。`issued` 且未过 `resume_until` 才复用原 `credential`；`processing` / `needs_reconciliation` 时停止新签发并核对原状态；`expired` 先查已有对象和保存结果，再明确启动新操作。不能换 ID 重领、重传已存在字节或通过重放延长原期限；`dedup_retention_seconds` 不是凭证有效期。`issued` 若缺少 `credential` 或 `resume_until`，保留原 ID 并暂停，报告状态不完整。
- OSS 已上传而保存受限或结果未确认时，保留 `data.uploaded_image={stage:oss_uploaded,url,client_request_id,task_id,request}`；`request` 是包含原 `image_urls/title/tags/topic_id/parent_id/client_request_id` 的完整保存请求，不再申请 token 或上传。将整个失败 JSON、`data` 或 `uploaded_image` 对象原样保存到权限 0600 的私有 JSON 文件，核对原结果并确认允许续接后，使用 `getnote save --image-url-file ./private-image-recovery.json -o json` 恢复原参数；有原 `task_id` 时只查询原任务，不再次保存。显式提供的标题、标签、库、父笔记和请求键必须与快照一致，冲突在发请求前拒绝。旧的仅含原 HTTPS 地址的文件仍可用，但必须同时传回原 `--idempotency-key` 以及原有的全部 `--title/--tag/--topic-id/--parent-id` 参数，不能省略或修改。恢复 JSON、凭证和对象私有地址不得贴聊天或放进命令参数。客户端已耗尽重试时停止本轮自动重试，报告等待建议并保留上述材料，不在外层重跑命令来重置重试预算。

### 异步超时与安全重试

- `getnote save ... -o json` 正常会等待最终结果；若退出码非 0 且输出含 `task_id`、`status=pending|processing`，操作结果仍不确定。
- 结果不确定时使用 `getnote task <task_id> -o json` 查询原任务。`done|success` 且有有效 `note_id` 后再读取笔记；`failed` 时展示 `error_msg` 或 `msg`。
- 超时、断流或网络错误后禁止直接再次保存；先查询原任务或最近笔记。明确 `not_started/retry_same_operation` 的有界重试交给客户端；其它结果未知的写操作先核对原结果，不凭 `retryable=true` 重复创建。

## 查询和深层读取

1. “最近、列表、有哪些”使用 `getnote notes`；有明确书名或引用来源时按上面的来源/知识库路线查找，模糊主题才交给搜索 Skill。
2. 用户给出 ID 时直接读取详情；雪花 ID 全程按字符串原样传递。“这条笔记”只复用当前会话中已经由 CLI 返回并验证过的字符串 ID。当前 CLI 若不能直接接收某种私有链接，就先请用户提供 ID，不能自行截取、猜测或转成数字。
3. 用户只要列表时展示标题、字符串 ID 和真实 `note_url`。用户明确要某条或某来源的划线、原文、评论时，定位匹配候选后直接读详情完成请求，不额外等待用户选择；仅在候选仍有歧义、无法确认目标时请用户选择。
4. 不确定笔记类型时先读 `getnote note <id> -o json`：
   - 引用/链接/文字原文：`original`；
   - 录音、会议、课堂逐字稿：`transcript`；
   - 图片、音频、文件：`attachments`；
   - 章节时间点与会议过程：`chapters`，读取 `chapter_timeline.items`，保留规则解析来源 `source`；录音 moments 使用 `timeline`，两者不是同一份数据；
   - 用户现场快捷记录：`quick-note`；
   - 会议待办：`todos`，必须保留 `source`，不得把规则解析结果说成上游原生待办。
5. 不拿 `content` 中的 AI 摘要冒充原文。
6. 标记从 `getnote marks` 的 `data.marks[]` 读取，不使用 Timeline 的条数或内容替代。发芽从 `getnote sprouts` 列出报告，再用 `getnote sprout` 读取正文；`has_sprout=false` 如实表示没有可读报告，不把标记或笔记总结当作发芽。

## 修改、删除和分享

1. 先读取目标笔记和当前版本，确认用户指向的对象。
2. 追加或前置内容必须使用 CLI 当前帮助中对应的增量语义，不用覆盖模拟追加。
3. 覆盖正文、替换全部标签、删除和公开分享必须先确认；确认后才使用 `--yes`。
4. 分享录音类笔记时，确认话术必须说明公开链接是否包含音频；用户不希望公开音频时使用 CLI 帮助中的 `--exclude-audio`。不能替用户默认决定音频公开范围。
5. 用户未要求公开时只返回私有 `note_url`，不自动生成分享链接。

## 每条命令的结果与回复格式

| 命令 | 成功结果必须包含 | 回复规则 |
|---|---|---|
| `getnote save … -o json` | `success=true`、`data.note.note_id/title/note_url` | 回复“已保存《标题》”和真实链接。链接/图片先只得到 `task_id` 时还未成功，继续查任务。 |
| `getnote image-config -o json` | `success=true`、`data.runtime` | 读取当前策略与恢复开关；不硬编码频率或上传限制。 |
| `getnote image-token <extension> -o json` | `success=true`、`data.access_url` 等临时凭证 | 仅机器读取；能力支持时保留同一 `--operation-id`。 |
| `getnote image-operation <operation_id> -o json` | `success=true`、`data.operation_id/state/resume_until`，可选 `credential` | 按上面的状态分流，凭证不回显。 |
| `getnote task <task_id> -o json` | `data.task_id/status/note_id?/msg?/error_msg?` | 仅 `done`/`success` 且有 `note_id` 为完成；`pending`/`processing` 是处理中；`failed` 说明真实原因。 |
| `getnote notes -o json` | `data.notes[].note_id/title/note_url`；新筛选响应另有 `pagination` | 返回标题、字符串 ID 和真实链接。新筛选按 `pagination.has_more/next_cursor` 翻页；仅无 `pagination` 的旧响应按 `has_more/cursor`。旧 `total` 不能当作筛选后数量。 |
| `getnote note <id> -o json` | `data.note.note_id/title/note_url/note_type`，按需读 `content`；可选 `generation_status` | 先给摘要和链接；私密全文只在用户明确要求时展开。`generation_status` 存在且不是 `completed` 时正文不是最终内容，稍后再读详情。 |
| `getnote note outline <id> -o json` | `data.id/text/total/version/offset_unit` | 目录不是正文；使用返回的 UTF-16 offset。 |
| `getnote note section <id> -o json` | `data.text/version/offset_unit` | 节选/关键词定位；保持版本，读完停止。 |
| `getnote note original <id> -o json` | `data.note_id/title/original/original_source` | 只把 `original` 当原文；原文不可用会失败，不能拿评论或摘要补全。 |
| `getnote note transcript <id> -o json` | `data.note_id/title/transcript` | 仅录音类笔记可用；不可用时如实说明。 |
| `getnote note attachments <id> -o json` | `data.note_id/title/attachments[]` | 列出真实附件，不把笔记封面冒充附件。 |
| `getnote note timeline <id> -o json` | `data.note_id/title/timeline` | 仅在存在录音/会议时间线时展示。 |
| `getnote note chapters <id> -o json` | `data.note_id/title/chapter_timeline` | `items[].start_ms/end_ms` 为毫秒；仅用下一章起点推导缺失的结束时间，标记 end_source=next_chapter_start，末章未知为 null；空数组表示无可解析章节，不拿标记补齐。 |
| `gnote note quick <id> -o json` | `data.note_id/title/quick_note` | 返回现场快捷笔记；旧环境回退 `getnote note quick-note`。 |
| `getnote note todos <id> -o json` | `data.note_id/title/meeting_todos[]` | 保留每项 `source`；这是从明确会议总结章节按规则解析，不说成上游原生待办。 |
| `getnote note update <id> … -o json` | `success=true`、`data?` | 修改正文或全量标签前必须 `--yes`；需要展示最终内容时再读一次 `note`。 |
| `getnote note delete <id> --yes -o json` | `success=true`、`data?` | 只能说“已移入回收站”，不是永久删除。 |
| `getnote note share <id> --yes -o json` | `success=true`、`data.note_id/share_id/share_url` | 只返回真实 `share_url`，并明确其为公开链接。 |

API 失败时回复失败步骤、`error.message/reason`、是否可重试和 `request_id`；不能把 HTTP 200 当业务成功。

群聊或共享会话中只先展示必要标题和链接，不主动展开私密全文。

- 引用原话、数字、日期或上限前，先核对实际读取的正文或对应分段；列表预览和搜索片段只用于定位。出处按实际读取范围列出；有待读或未覆盖的资料就说明缺口，不能宣称全部读完。

## 安全追加笔记

用户要“追加新进展”时，先 `getnote note <id> -o json` 核实原文、目标和数字 `version`，确认新增内容，再执行 `getnote note append <id> --content "仅本次新增内容" --expected-version <version> --request-id <唯一编号> --yes -o json`。只追加，原文保留；替换仍用 update。结果不确定先核对原笔记，不换编号盲重试；版本冲突重新确认，不自动读新版本重写。同一次重试保持内容、版本和请求编号完全一致。
