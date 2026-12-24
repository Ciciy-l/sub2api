# Leyia 用量扩展适配器（本地实验）

每笔主用量最多附加一条观测。三个开关分别在进程启动时读取，只有值为 1 时才启用，默认全部关闭。所有开关关闭时不连接扩展库。开启实验只使用全新隔离库。旧版 LEYIA_REQUEST_METRICS 不会自动开启新增字段。

| 环境变量 | JSON 字段 | 口径和权限 |
|---|---|---|
| LEYIA_REQUEST_METRICS | request_body_bytes | 解压后、JSON 规范化前的客户端正文长度。本人列表、本人详情和完整管理员列表可见。 |
| LEYIA_UPSTREAM_ATTEMPTS | upstream_attempts | 标记的主推理 HTTP 请求提交给 HTTP 客户端的次数，含第一次。仅完整管理员列表。 |
| LEYIA_UPSTREAM_BYTES | upstream_request_body_bytes | 最后一次标记的提交在传输压缩前的正文长度。仅完整管理员列表。 |

受限管理员使用原有白名单。开关同时控制写入和历史数据显示。字段缺失代表未知，已确定的空正文可以显示为 0 B。次数只统计应用层提交，不能推断供应商收包或重试计费。尝试次数和上游大小可独立于入站大小存在。API 之外的界面展示需要单独适配。

## 协议和计费边界

- HTTP 在公共读取函数中取得解压后的原始缓冲区长度，同一请求多次预读只取首次。multipart 按整个表单计数。入口白名单见 hooks/endpoints.go，加入路径只表示可以采集，最终仍须有关联的主用量新行。
- Responses WebSocket 用已有的逐轮回调数据按 turn 取长度，包含首轮。记录的是应用层当轮 payload，经过重放或重建的帧可能与原始字节不同。无帧、重连及 WebSocket 上游不推算 HTTP 尝试次数。
- 三条 HTTP 链共用同一请求级采集器。OpenAI 在可选传输压缩前标记。Anthropic 和 Gemini 各在服务装配处包装 HTTPUpstream，仅标记推理请求。两个入口 Do 和 DoWithTLS 都只向下一层透传一次，最终由 repository 的 doUpstreamRequest 在调用 HTTP 客户端前计数。请求构造、选路失败、预检、探测、模型列表、令牌计数和缓存管理不计数。
- 首次直发为 1，同号重试、参数修正后重发、切换协议再发以及重新选回原账号都逐次计入。每次提交同时更新末次长度，未知长度必须清除旧值。该长度取自传输压缩前的 ContentLength，已编码或流长未知时省略。计数不能代表供应商实收次数。遇到已识别的插件接管、重定向等无法完整观察的发送时舍弃上游字段。
- 直接验证范围包含 OpenAI HTTP、Anthropic Messages、Gemini 生成和 Interactions、Chat 与 Responses 转发及 Messages 的跨协议转发。Gemini 原生模型操作仍受官方 Gemini 路由约束。Vertex、Bedrock 和 Code Assist 只做路径单测。Antigravity、其他未标记的自定义发送、WebSocket 上游、异步和实时音视频超出本轮范围，混用未标记传输可能造成计数不全。独立计费的搜索、Grok 音视频和 Gemini 缓存记录继续由 isForcedUsageBillingRequestID 排除。
- 新指标沿用同一个队列、连接池、批写、清理和每页至多一次批查。只保留标量。采集器在请求内同步，交给计费任务时复制值快照。SQL 使用真实新增行和 owner 匹配，绝不根据重试次数生成额外用量行。

## 迁移与回退

LEYIA_METRICS_DAYS 默认 30，范围 1–3650。迁移仅操作 leyia schema。不可改写 001.sql，002 允许正文列为空并添加次数，003 添加上游长度。三版在同一事务中按序校验并执行，任一失败会回滚本轮迁移并禁用扩展。关闭全部开关后重启即可停用，保留已有表，清理也停止。旧程序读取包含空正文列的新数据时会缺少扩展结果，回退旧程序时先禁用扩展。

## 新增同类指标时的边界

| 既有文件 | 需要保留的接入逻辑 |
|---|---|
| cmd/server/main.go | 启动时注册，应用关闭后注销。具体初始化在新增的 leyia_usage.go。 |
| internal/pkg/httputil/body.go | 读取成功后只传长度，不能把正文传到异步任务。 |
| internal/handler/openai_gateway_handler.go | 异步任务只复制类型明确的快照，WebSocket 按轮提交。 |
| internal/service/gateway_service.go | 构造网关时用 leyiaAnthropicUpstream 装配发送标记，保留原有代理和 TLS 参数。 |
| internal/service/gemini_messages_compat_service.go | 构造 Gemini 兼容服务时用 leyiaGeminiUpstream 覆盖原生、转换与内部重试。 |
| internal/service/openai_plugin_transport.go | 插件接管时标记未知，直连时在可选压缩之前标记主请求及其长度。 |
| internal/repository/http_upstream.go | 在调用 HTTP 客户端前统计已标记的请求，识别无法计量的二次发送。 |
| internal/service/gateway_usage_billing.go | 排除独立计费事件，超时兜底重新创建上下文时补回快照。 |
| internal/repository/usage_log_repo_insert.go | 保留去重、冲突和回退语义。仅确认新增后通知，批量返回值核对身份。 |
| internal/handler/usage_handler.go | 本人列表及单条，在既有权限检查后附加字段。 |
| internal/handler/admin/scoped_admin_usage_response.go | 完整管理员列表，受限管理员仍先走原白名单。 |

在已有采集点可取得的新数据，只扩充 internal/leyia 内的快照、选项、独立字段投影、迁移和批量存取。新增数据源需要重新核对事件边界。采集、排队、存储和读取均需允许单项数据缺失。用量关联、去重和权限必须继续由原有宿主逻辑决定。

只在启动时装配一个受信任的 Adapter，禁用重复注册。TryRecord 只入有界队列，禁止同步 I/O。读取最多每页一次，按用量 ID 和所有者联合匹配。回调异常时丢弃指标。适配器不承诺对阻塞或不可信插件的进程隔离。最佳努力批写有样本时仍依赖 PostgreSQL RETURNING，须复核 SQL 变更及延迟。没有样本继续 ExecContext。外层 Ent 事务、空请求 ID 等不确定路径不补写。扩展池上限 2，读 100ms，写 250ms，队列容量 4096。达到 256 条立即唤醒并连续写完已满的批次，零散样本每 25ms 刷新一次。关停时先注销并停止接收，当前操作返回后以共用 1 秒预算排空队列，含最后一个不足 256 条的批次。队列满、写入失败、超出排空时限或进程被强制结束仍可能缺样。dropped 记录未入队或关停超时后放弃的样本，failures 还包含查询、清理和写入失败，不能直接换算为丢样率。每分钟清理最多 2000 条过期记录并检查 2000 条孤儿记录。

## 在项目根目录执行本地预检

    backend/internal/leyia/preflight.sh 3922d957d HEAD eb78a3370 998890b2d

四项依次为扩展前、仅含该试点的本地提交、旧官方提交和新官方提交。脚本只分析该范围的 backend/。它使用临时索引和无分支引用的 Git 对象，将扩展分别套到两版官方源码，再检查合并结果是否与新基线直接重放的文件树完全一致。不检查其他 Fork 功能、前端、标签发布或部署。即使树相同仍应复核接口语义并执行测试。实际发布继续遵守仓库 FORK_OPERATIONS.md 的精确官方标签和审核要求。候选分支只有在包含原目标分支历史时才可以快进。

## 复验

在 backend 下运行 go build ./cmd/server、go test -race ./internal/leyia/...，以及 go test -tags unit ./internal/repository ./internal/handler ./internal/handler/admin ./internal/service -run 'TestLeyia|TestScopedAdminUsageList'。实际 PostgreSQL 测试仅在隔离且无端口暴露的临时网络执行，数据库别名 leyia-pilot-pg。分别新建空库 leyia_test 和 leyia_adapter，以 LEYIA_DISPOSABLE_TEST=1 运行 TestMetricsPostgres 和带 unit 标签的 TestLeyiaAdapterPostgres。测试会创建、删除测试库对象，不可复用现有数据库。

## 第三版验证基准

- 起点 ee6ab0098。ea9689af0 补充入口读取与逐轮回调。142b5601f 增加上游发送事件后冻结 9 个宿主文件。fceff7de1 在相同事件上增加上游正文大小。用 git diff --exit-code 142b5601f 7f018a699 -- . ':(exclude)backend/internal/leyia/**' 在仓库根目录检查冻结边界。
- 仅用 Docker 内部网络、PostgreSQL 16、Redis 7 和模拟上游，独立开关组合用 000 到 111 表示，依次为入站大小、尝试次数、上游大小。每组请求按服务器返回的客户端请求 ID 匹配主行，与模拟端的提交顺序、正文长度和最终账号比对。
- Chat 和 Responses 分流式与非流式，直发、同号重试、换号、同号再换号、字段修正、最终拒绝，每格 20 次。全关和全开各 480 次，其中 400 笔有用量，80 次拒绝无用量，各提交 880 次，双方各扣 0.14。另对全部八组开关每格 2 次，检查未开启字段均为空。独立协议组每种状态 17 笔，包含 JSON 图片和 multipart 编辑。
- 本地模拟数据用于核对字段、计费与开关。性能结果不能推算线上负载。真实数据库返回途中断线、真实供应商行为、完整管理员登录后查看与受限管理员端到端访问均需额外验证。

## 第四版跨协议验证

代码基准 761cf8819。相对第三版 7f018a699，增加两个服务装配点，原有 9 个宿主文件均未改动。没有数据库迁移、开关、用户投影或计费逻辑变化。Go 回归可运行 go test -tags unit -count=1 ./internal/leyia/... ./internal/service -run TestLeyia 以及 go test -race -count=10 ./internal/leyia/... 。

真实网关使用隔离的 PostgreSQL 16、Redis 7 和模拟上游。为同一公开模型建立独立复合分组，通过显式模型映射和优先级排列候选平台。逐笔用合成标识对应模拟端请求顺序，再按网关生成的请求 ID 对应主用量行，最后用真实行 ID 对应扩展表。检查上游末次长度、累计次数、入站长度、最终账号、模型、接口、用户扣费和开关差异。

| 每个开关状态的用例 | 请求 | 模拟端收到 | 主用量 |
|---|---:|---:|---:|
| 6 种双平台和 6 种三平台顺序，3 个入口，流式与非流式，每格 20 次 | 1440 | 3600 | 1440 |
| 同号再切换和全部失败 | 72 | 504 | 36 |
| 普通 Gemini 账号先内部发 5 次，再换平台 | 36 | 240 | 36 |
| 候选池循环，第 11 次才成功 | 36 | 396 | 36 |
| 修正字段重发与协议切换组合 | 36 | 132 | 36 |

每组 1620 次客户端请求、4872 次模拟端收包、1584 笔主用量，各扣 0.22743。全开得到 1584 行正确扩展数据，全关无扩展行。另测 8 种开关各 72 次。独立补测原生 Messages、Gemini GenerateContent、Interactions 的流式和非流式 502 后恢复。跨协议发送部分文本后断流时，每组 18 次均未再切换，按官方行为分别有 16 笔主用量、2 笔无用量。该组未并入上表。
