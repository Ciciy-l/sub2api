# Leyia 用量扩展适配器（Leyia .4）

每笔主用量最多附加一条观测。没有已保存配置时，三个开关分别在进程启动时读取，未设置时全部启用，显式 1 开启，显式 0、空值或其他非法值关闭对应项。全部关闭时仍保留配置读写与同步，暂停采集、用量补查和清理。开启实验只使用全新隔离库。停采后有单独清理模式。

| 环境变量 | JSON 字段 | 口径和权限 |
|---|---|---|
| LEYIA_REQUEST_METRICS | request_body_bytes | 解压后、JSON 规范化前的客户端正文长度。本人列表、本人详情和完整管理员列表可见。 |
| LEYIA_UPSTREAM_ATTEMPTS | upstream_attempts | 标记的主推理 HTTP 请求提交给 HTTP 客户端的次数，含第一次。仅完整管理员列表。 |
| LEYIA_UPSTREAM_BYTES | upstream_request_body_bytes | 最后一次标记的提交在传输压缩前的正文长度。仅完整管理员列表。 |

受限管理员使用原有白名单。开关同时控制写入和历史数据显示。字段缺失代表未知，已确定的空正文可以显示为 0 B。次数只统计应用层提交，不能推断供应商收包或重试计费。尝试次数和上游大小可独立于入站大小存在。仅完整管理员页面显式启用两项上游显示。个人页和现有导出列不展示这两项。

## 协议和计费边界

- HTTP 在公共读取函数中取得解压后的原始缓冲区长度，同一请求多次预读只取首次。multipart 按整个表单计数。入口白名单见 hooks/endpoints.go，加入路径只表示可以采集，最终仍须有关联的主用量新行。
- Responses WebSocket 用已有的逐轮回调数据按 turn 取长度，包含首轮。记录的是应用层当轮 payload，经过重放或重建的帧可能与原始字节不同。无帧、重连及 WebSocket 上游不推算 HTTP 尝试次数。
- 三条 HTTP 链共用同一请求级采集器。OpenAI 在可选传输压缩前标记。Anthropic 和 Gemini 各在服务装配处包装 HTTPUpstream，仅标记推理请求。两个入口 Do 和 DoWithTLS 都只向下一层透传一次，最终由 repository 的 doUpstreamRequest 在调用 HTTP 客户端前计数。请求构造、选路失败、预检、探测、模型列表、令牌计数和缓存管理不计数。
- 首次直发为 1，同号重试、参数修正后重发、切换协议再发以及重新选回原账号都逐次计入。每次提交同时更新末次长度，未知长度必须清除旧值。该长度取自传输压缩前的 ContentLength，已编码或流长未知时省略。计数不能代表供应商实收次数。遇到已识别的插件接管、重定向等无法完整观察的发送时舍弃上游字段。
- 识别出未标记主 POST 或主 WebSocket 写入时，整条链的上游字段置为未知，后续成功也不恢复，保留入站数据。丢失上下文、未知路径或绕过提交点的发送无法自动识别。探测和预热不影响已采集值。
- 异步边界只复制数值快照。有样本的最佳努力批写依赖 RETURNING，按 request_id、api_key_id 和所有者核对新增行，无样本仍走 ExecContext。空请求 ID、外部事务、旧行冲突和未确认写入不补样。扩展写失败不触发主写重试。RETURNING 仍可能增加主库响应量和延迟。
- 本人页核验每行归属，完整管理员只补已授权记录。每页至多一次扩展查询，匹配真实 ID 和所有者。受限管理员仅走原白名单。隔离用合成账号登录并校验本人 HTTP 响应。新库未签署合规声明，完整管理与受限密钥在 HTTP 层都须返回 423。另测管理员投影与序列化。

## 永久约定：独立存储 Leyia 自有配置和数据

所有 Leyia 扩展只允许在同一 PostgreSQL 的 leyia schema 使用自有表，禁止将自有键、JSON、回退副本写入官方 settings 或其他官方表。禁止修改官方表结构、Ent 和官方迁移。即使存储失败也要守住此边界。只复用管理页面、认证及权限。迁移 004.sql 新建 leyia.settings，与 leyia.request_metrics 共用 leyia.migrations 版本和校验和账本。旧迁移不可修改。备份及恢复须覆盖整个 schema。

新模块在 leyia.settings 使用独立 name、类型明确的 value 对象及 revision 自增版本。需要新表时追加下一个编号 SQL 并在 metrics.go 末尾登记。新增配置须定义字段类型、默认值、归属、权限、保留期、关闭行为和生效时点，加入专用模块接口及 LeyiaSettings.vue 中英文分区，更新前进预检。禁止复用通用设置保存按钮。隔离入口 isolated.sh 运行 TestLeyiaControls，比较切换前后官方 settings 全行、public 列和索引。

当前模块名 usage。GET 和 PUT /api/v1/admin/settings/leyia 只接受通过合规守卫的完整管理员 JWT。PUT 必须包含 body、attempts、upstream、days 与 revision。版本过期返回 409，重新读取后再决定是否修改。存储错误返回 503，若提交结果未知须重新加载。未保存时先取环境变量，再取内置值。保存后整组优先，清理模式仍是最高优先级且禁止保存。清理模式遇到无配置表的实例不会建表，管理接口不可用。

成功提交后更新本进程快照。用量请求不查询配置表。每个实例每两秒读取一行进行同步，管理页重新加载会主动刷新。数据库故障时保留最近成功值，初次读取失败则暂停采集。多实例使用相同的环境默认值。清理与保存共用事务锁，清理前核对版本，避免滞后实例按过期配置删除数据。已排队样本可继续落库，已发出的响应不会撤回。跨切换的在途请求可能缺项，关掉后重新开启不会补采。

## 存储、关停和排障

正常启动时即使初始全关也在独立池内校验并执行 leyia 自有迁移，4 秒预算，事务失败回滚并禁用扩展。在管理页关闭全部开关并保存即可停止观测，无须删表或重启。仅清理已有数据时设置 LEYIA_CLEANUP_ONLY=1 并重启，优先于采集开关，不执行迁移、不注册读写。没有扩展表时退出清理，建表后需重启。

LEYIA_METRICS_DAYS 限 1 至 3650，默认 30，非法值禁用扩展。扩展行按 created_at 判断，过期立即停止返回。清理会删除过期行和找不到同 ID、同所有者主用量的孤儿。恢复数据库时务必先配套恢复主用量和扩展行，再启用清理。

读写池最多 2 连接。读 100ms，写 250ms，队列 4096，满 256 条主动唤醒，零散样本每 25ms 刷新。关停先注销，当前批返回后共用 1 秒排空。清理独用 1 连接，事务级尝试锁，每步限 500ms，最多删除 2000 条过期行、核查 2000 条孤儿候选。固定 ID 上界，提交成功才推进，扫完从低 ID 回绕。游标只在内存，重启从头扫。每次最多 32 步或约 2 秒，积压时隔 1 秒继续，空闲、争锁或失败隔 30 秒。取消后最多等清理 1 秒。仍有共享数据库 IO 竞争，不能保证任意写入速率下均能追平。

日志 leyia metrics 只含汇总数字，随进程重置。常规汇总为 INFO。拒绝、丢弃、读写异常或清理失败及超时的累计计数增加时，本轮为 WARN，并用对应的 _delta 字段记录新增量。累计值未变时不重复告警。单独的 incomplete、primary_unknown 或清理争锁仍按观测计数记录。

- queue 为队列长度，accepted 为入队数，refused 为无效入参，dropped 含 queue_full 与 shutdown_drop，written 和 conflict 为确认写入和冲突。write_unconfirmed 按样本计，含扩展写失败或结果不明。read_errors、io_timeouts 按操作计。
- primary_unknown 按最佳努力批写回执异常涉及的待确认观测计，可能重复或随后获主写兜底。incomplete 是链路不完整的采集器数。这些计数不能相加推断精确丢样率或缺失主行。
- expired、orphans、passes 记录清理结果，cleanup_errors、cleanup_timeouts 和 cleanup_busy 区分失败、超时和争锁。last_cleanup_unix 是最后成功批次时间，expiry_lag_s 是最老过期行滞后秒数，-1 表示未知。持续增长或长期无成功批次时检查锁、索引和存储压力。

## 宿主接入点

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
| internal/service/openai_ws_forwarder_v2.go | 第五版新增。在预热完成后、写主帧前使 HTTP 上游字段失效。 |

## 可重复验收

在 backend 下使用仓库指定 Go、Python 3 和本机 Docker。脚本建立内部网络和临时容器，不发布端口。PostgreSQL 16 使用 tmpfs，Redis 7 和 Node 24 模拟端无外部连接。勿在已有库单独运行带 LEYIA_DISPOSABLE_TEST 的测试。

    go test -race -count=1 ./internal/leyia/...
    go test -count=1 -tags unit ./internal/repository ./internal/service ./internal/handler ./internal/handler/admin -run 'TestLeyia|TestScopedAdminUsage'
    bash internal/leyia/isolated.sh

1. 迁移失败须完整回滚并保留零字节数据。模拟锁阻塞、缺表、队列满、停采清理、争锁及关停。10 万过期行与持续新增 2 万行并行，另在每扫 2000 行时追加 3000 行，确认回绕清除低 ID 孤儿。
2. 在真实 INSERT 完成后通过驱动注入一次回执丢失。有键主行保持唯一，空 ID 行在原主写兜底下出现两条，开关两组相同。扩展不得给冲突旧行补样。未覆盖真实断网的全部情形。
3. Chat、Responses、Messages 三入口各测流式及非流式，覆盖三种出站协议的双、三平台排列、同号重试后切换、全失败。默认全开与其余七种开关组合逐笔核对提交顺序、末次长度、入站长度、账号、主行、扣费与余额。原生 Gemini 入口和真实 WebSocket 服务器不在该矩阵中。临时库速度不能外推生产容量。

## 向前升级预检

本轮官方稳定 v0.2.32 为 998890b2d8841464191cea06a297b27d39adb2f6，功能起点为 v0.2.32-leyia.3 的 6f0c5cd89e47ae5021455befc3eb77f64b51511f。按 FORK_OPERATIONS.md 独立核对未来稳定 Release、tag 解引用与本地提交 SHA。脚本只验证本地提交图和补丁，不能认证 Release 身份。

    bash internal/leyia/preflight.sh --self-test
    bash internal/leyia/preflight.sh "$VERIFIED_FUTURE_SHA"

要求候选分支已提交，临时索引和对象退出即销毁。只接受当前官方基线的严格后继提交。自测用合成前进提交核对完整树，再故意改写 body.go 确认冲突被拒。普通预检列出重叠路径、迁移和工作流，仅为本轮代码路径引入 .3 的前置差异。已审前端范围锁定为 3922d957d 对应的 16 个文件。版本号、CI、部署覆盖文件和版本说明单列核对。临时树仅用于检查。另审 fork CI、升级器来源与版本比较、主写 SQL、权限及发送边界，在新基线独立分支上重做完整构建、隔离验收和 CI。文本可合并不保证语义正确。

## 官方服务状态

officialstatus 随 Leyia 进程启动和关闭，复用连接和现有表。独立行 leyia.settings.name='official_status' 保存 enabled、openai、claude、google、deepseek、grok 六个布尔值，interval 为 60、120 或 300 秒。缺行默认全部开启、120 秒、revision 0。配置错误停用并返回不可用，清理模式不启动。完整管理员 JWT 经 /api/v1/admin/settings/leyia/official-status GET/PUT 整体读写，PUT 带 revision，冲突 409。原子保存后本实例立即切换，其他实例约两秒同步。开关关闭取消对应抓取且丢弃快照。用户页面按下次轮询更新。

GET /api/v1/channel-monitor-v2/official-status 复用 V2 权限及模式检查。只在有访问时异步刷新，每个实例、每厂商共享内存快照，不写历史。固定 HTTPS 路径，单请求 8 秒、单厂商每轮共 15 秒、每个响应最多 3 MiB，不跟随跳转。无用户凭证或自定义 URL。组件正常与无活跃事件在前端统一显示正常。失效时不继续展示旧判断。Google 只自动覆盖 Vertex，AI Studio 单独链接。Flashduty 关联不明确时显示未知。官方源格式变化时更新解析器和样例，不影响站内聚合与选路。

每轮仅对超时、临时 DNS 故障或连接中断等瞬时网络错误等待 200ms 后再试一次。Google 的目录和事件共享这一次机会，等待、两接口及重试均受同一轮期限约束。取消、证书失败、非 200、超限和解析失败不即时重试。最终失败后 15 秒起由下一次访问触发新一轮，无历史成功时为 failed，有历史成功时为 stale，恢复后回到配置周期。只读接口立即返回内存结果。

失败尝试按厂商与固定接口代号记录尝试序号、类别、阶段、DNS/TCP/TLS 毫秒数、首字节与总耗时、复用、状态码、已读字节数和缓存年龄。-1 表示未取得对应耗时或无缓存，状态码 0 表示未收到响应头。不记录地址、正文或底层错误文本。

Grok 读取 https://status.x.ai/api/status 的 api 组件，排除 api-console 和其他产品。旧配置缺少 grok 时默认启用，旧表单写入保留当前开关。开发者版 Gemini 只提供链接。
