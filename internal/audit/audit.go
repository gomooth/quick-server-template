// Package audit 管理端操作审计的机制层（平台层职责，production-ready
// item 8）：请求级采集中间件（采集段 defer 化——panic 请求也落一条
// Status=500 的审计行后上抛，兜底归外层 Recovery）+ 异步缓冲批量落库
// （不阻塞请求、不反压业务）。
//
// 装配关系（各层解耦键）：
//   - 消费者在 adminport（Mount：Use + 启动 writer + 释放链登记 flush）
//   - 身份注入在 account guard 链尾，经 IdentityKey 写入（模块→平台，靠键
//     约定传递——平台不 import 模块，archtest 红线保持成立）
//   - 持久化在 internal/store/auditstore（Entry 别名共用同一份数据定义）
//   - 查询面在 shared/audit/api（经 account 代挂 AdminGuard 组）
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"server-api/internal/global"
	"server-api/internal/store/auditstore"
	sharedaudit "server-api/shared/audit"

	"github.com/gin-gonic/gin"

	"go.opentelemetry.io/otel/trace"
)

// IdentityKey gin context 身份键——shared/audit 契约的常量别名（单一值定义：
// 写侧 account guard 链尾与读侧本中间件经 shared/audit 共用）。
const IdentityKey = sharedaudit.IdentityKey

// Identity 审计身份——shared/audit 契约的类型别名（guard 注入；未认证/登录
// 端点为空值）。
type Identity = sharedaudit.Identity

// Entry auditstore.Entry 的别名：机制层与持久层共用同一份数据定义（消除漂移）。
type Entry = auditstore.Entry

// IdentityFrom 读取 guard 注入的审计身份（未注入/类型误用返回零值, false）。
func IdentityFrom(c *gin.Context) (Identity, bool) {
	v, ok := c.Get(IdentityKey)
	if !ok {
		return Identity{}, false
	}
	id, ok := v.(Identity)
	if !ok {
		return Identity{}, false
	}
	return id, true
}

// —— 采集中间件 ——

// 免记清单：探针/静态资源（高频、零审计价值，且探针会被外部监控系统打爆）。
var auditFreeRoutes = map[string]struct{}{
	"/ping":     {},
	"/healthz":  {},
	"/readyz":   {},
	"/endpoint": {},
}

const auditFreePrefix = "/storage"

// auditMaxBodyBytes body 预读上限（1MB，login_rate_limit 同款）：审计中间件
// 挂全端口（含公开登录端点）。预读只发生在 Content-Length 已知且 ≤上限时；
// 超上限或长度未知跳过预读（护栏语义见 snapshotRequest）。
const auditMaxBodyBytes int64 = 1 << 20

func skipAudit(path string) bool {
	if _, ok := auditFreeRoutes[path]; ok {
		return true
	}
	return strings.HasPrefix(path, auditFreePrefix)
}

// auditEnabled 每请求读 [server.admin].audit.enabled（热更生效）。默认关、
// 显式 enabled=true 才开（用户裁定 2026-11-28，翻转原「缺省=开」）；
// 运行期热开仅恢复采集——audit_logs 表随启动态迁移门控（bootstrap），
// 热开而未建表时写入失败走既有丢批路径（不 panic 不阻塞请求，见
// writer.persist）。
func auditEnabled() bool {
	return global.Config().Server.Admin.Audit.Enabled
}

// Middleware 构造审计采集中间件。port 记入行（当前恒 "admin"）；sink 为 Entry
// 出口：生产=异步 writer.record（Mount 接线），测试注入 fake 收集。
func Middleware(port string, sink func(Entry)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if skipAudit(c.Request.URL.Path) {
			c.Next()
			return
		}
		if !auditEnabled() {
			c.Next()
			return
		}

		start := time.Now()
		rawQuery, body := snapshotRequest(c)
		// 采集段 defer 化：panic 穿透时也落一条审计行后再 re-panic（上抛给
		// 外层 Recovery——Recovery 在 httpserver.Setup 链、本中间件挂其内侧；
		// 职责不夺，响应终态仍由 Recovery 决定）。panic 行 Status 记 500
		//（对齐 Recovery 终态；此时 writer 常仍是未写的缺省 200，记实际值
		// 会失真）。正常路径与原同步采集等价。
		defer func() {
			r := recover()
			e := Entry{
				Port:       port,
				Method:     c.Request.Method,
				Route:      routeOf(c),
				Status:     c.Writer.Status(),
				LatencyMs:  time.Since(start).Milliseconds(),
				IP:         c.ClientIP(),
				UA:         c.GetHeader("User-Agent"),
				TraceID:    trace.SpanContextFromContext(c.Request.Context()).TraceID().String(),
				BodyDigest: digestOf(c, rawQuery, body),
			}
			if id, ok := IdentityFrom(c); ok {
				e.UserID, e.Account, e.Role = id.UserID, id.Account, id.Role
			} else {
				// 登录端点（无 guard）：identity 空 → Account 回退 body 的 account 原值
				//（account 非敏感键，不经脱敏——落行后可按账号检索登录爆破痕迹）
				e.Account = accountFromBody(body)
			}
			if r != nil {
				e.Status = http.StatusInternalServerError
			}
			sink(e)
			if r != nil {
				panic(r)
			}
		}()
		c.Next()
	}
}

// snapshotRequest 预读请求快照：GET 与 multipart 不读体（body 返回 nil）；
// 其余方法在 Content-Length 已知且 ≤1MB 时经 MaxBytesReader 预读并立即
// 回填（GetRawData 会抽干请求流，handler 的绑定不受预读影响——形态对照
// login_rate_limit.go）。
// multipart 豁免：MaxBytesReader 会截断上传流，破坏 >1MB 的文件上传
// （admin 文件域在审计覆盖面内，二进制体对参数快照也无意义）——快照退回 query。
// 大 body 护栏（评审 Important：by-base64 回归）：ContentLength 超上限、或
// 未知（-1/chunked）时跳过预读——MaxBytesReader 截断后读错误被吞、截断
// 字节回填 handler，绑定截断 JSON 必 400（base64 膨胀 4/3，>~768KB 上传全
// 失效）。不包裹不读取，原始 body 原样到达 handler，快照退回 query。
func snapshotRequest(c *gin.Context) (rawQuery string, body []byte) {
	rawQuery = c.Request.URL.RawQuery
	if c.Request.Method == http.MethodGet {
		return rawQuery, nil
	}
	if strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/") {
		return rawQuery, nil
	}
	if c.Request.ContentLength < 0 || c.Request.ContentLength > auditMaxBodyBytes {
		return rawQuery, nil
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, auditMaxBodyBytes)
	b, _ := c.GetRawData()
	c.Request.Body = io.NopCloser(bytes.NewReader(b))
	return rawQuery, b
}

// digestOf 按 brief 钉死：GET 取 query、其他方法取 body 快照；multipart
// 与跳过预读的大 body（body nil）退回 query 快照。body 形态路由与 CT
// 声明解耦（评审 Important：畸形 CT 绕过键掩码——JSON body 配
// form-urlencoded 头走 k=v 路径，串内无 `=`、Cut 失败退化整串 PII 掩码，
// 口令明文）：JSON 形态（`{`/`[` 开头）走 JSON 键扫描；其余一律走
// query 同款 k=v 键名脱敏（CT 缺失/撒谎的 k=v body 同样命中键掩；
// 非 k=v 杂体无 `=` 段在 sanitizeQuery 内退化为整串 PII 掩码）。
func digestOf(c *gin.Context, rawQuery string, body []byte) string {
	if c.Request.Method == http.MethodGet || body == nil {
		return sanitizeParams(rawQuery, nil)
	}
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return sanitizeParams("", body)
	}
	return sanitizeParams(string(body), nil)
}

// routeOf 路由模式优先（FullPath，可聚合）；未匹配路由（404）回退原始路径。
func routeOf(c *gin.Context) string {
	if p := c.FullPath(); p != "" {
		return p
	}
	return c.Request.URL.Path
}

// accountFromBody 从 body 快照提取 account 原值（登录端点 identity 回退路径）。
func accountFromBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var in struct {
		Account string `json:"account"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &in); err != nil {
		return ""
	}
	return in.Account
}

// —— 脱敏纯函数 ——

// auditDigestMaxBytes 快照字节上限。
const auditDigestMaxBytes = 512

// sensitiveKeyWords 键名归一化包含匹配的敏感词：键名 lower + 去掉 `_`/`-`
// 后 contains 任一词即命中（驼峰 oldPassword、下划线 access_token、连字符
// api-token 等形态变体全部折叠命中；键值本身含敏感词的键也会掩——过掩是
// 安全方向）。评审 Critical：原精确等于匹配漏掉改密端点的 oldPassword/
// newPassword，旧+新口令明文落 audit_logs.BodyDigest。apikey 一词补齐
// api_key/apiKey 归一化形态（Task 2）；monkey/keyboard 等常规键不含该词
// 子串、不误伤，`key` 精确匹配语义不动。
var sensitiveKeyWords = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"authorization",
	"apikey",
}

// normalizeKey 键名归一化：trim 空白 + lower + 去掉 `_`/`-`（形态折叠）。
func normalizeKey(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	k = strings.ReplaceAll(k, "_", "")
	return strings.ReplaceAll(k, "-", "")
}

// isSensitiveKey 敏感键判定：归一化后 contains sensitiveKeyWords 任一；
// `key` 单词 contains 过宽（keyword 等常规键误伤）保留精确匹配。
func isSensitiveKey(k string) bool {
	nk := normalizeKey(k)
	if nk == "key" {
		return true
	}
	for _, w := range sensitiveKeyWords {
		if strings.Contains(nk, w) {
			return true
		}
	}
	return false
}

// PII 掩码：18 位身份证（末位可 X）先于 11 位手机号替换——先长后短，避免
// 长数字串被手机号正则先行击碎（RE2 无 lookbehind，用替换顺序近似边界）。
var (
	piiIDCardPattern = regexp.MustCompile(`\d{17}[0-9Xx]`)
	piiPhonePattern  = regexp.MustCompile(`1[3-9]\d{9}`)
)

// maskPII PII 正则掩码：手机号保留前 3 后 4、身份证保留前 4 后 4。
func maskPII(s string) string {
	s = piiIDCardPattern.ReplaceAllStringFunc(s, func(m string) string {
		return m[:4] + "**********" + m[14:]
	})
	return piiPhonePattern.ReplaceAllStringFunc(s, func(m string) string {
		return m[:3] + "****" + m[7:]
	})
}

// sanitizeParams 生成请求参数的可读脱敏快照（≤512 字节）：
//   - query 段（k=v 键值对，query 与 form-urlencoded body 共用）：敏感键的
//     值掩 ****，其余值做 PII 掩码
//   - body 段：JSON 键扫描（任意深度）——敏感键的值整体掩 ****，字符串值做
//     PII 掩码；非 JSON body 退化为整串 PII 掩码（无法识别键）
//
// 两段非空时以 "&" 拼接（query 在前）；生产调用按形态二选一传入（GET 与
// 跳过预读的退回只传 query 槽、`{`/`[` 开头的 JSON 形态只传 body 槽；k=v
// 形态 body（含 CT 缺失/撒谎）亦走 query 槽——形态路由在 digestOf）。
// 截断按字节上限、回退到最后一个合法 UTF-8 边界
// （非法 UTF-8 字节写 MySQL utf8mb4 列会拒整批落库）。
func sanitizeParams(rawQuery string, body []byte) string {
	var parts []string
	if rawQuery != "" {
		parts = append(parts, sanitizeQuery(rawQuery))
	}
	if len(body) > 0 {
		parts = append(parts, sanitizeBody(body))
	}
	out := strings.Join(parts, "&")
	if len(out) > auditDigestMaxBytes {
		out = truncateRuneSafe(out, auditDigestMaxBytes)
	}
	return out
}

// sanitizeQuery k=v 键值段脱敏（query 串与 k=v body 共用同一处理路径：
// 键名归一化包含匹配敏感词 → 值掩 ****，其余值 PII 掩码）。
func sanitizeQuery(rawQuery string) string {
	pairs := strings.Split(rawQuery, "&")
	for i, p := range pairs {
		if p == "" {
			continue
		}
		k, v, found := strings.Cut(p, "=")
		if !found {
			pairs[i] = maskPII(p)
			continue
		}
		if isSensitiveKey(k) {
			pairs[i] = k + "=****"
			continue
		}
		pairs[i] = k + "=" + maskPII(v)
	}
	return strings.Join(pairs, "&")
}

// sanitizeBody JSON body 键扫描脱敏；非 JSON 退化为整串 PII 掩码（无法识别
// 键）。k=v 形态不进本函数——由 digestOf 按 body 形态改走 sanitizeQuery
// 键名脱敏路径（口令等敏感键不得明文落库，含畸形 CT 场景）。
func sanitizeBody(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber() // 保留数字字面量原样（float64 往返会改写大数形态）
	var v any
	if err := dec.Decode(&v); err != nil {
		return maskPII(string(trimmed))
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // 可读快照，不做 HTML 转义噪音
	if err := enc.Encode(sanitizeJSONValue(v)); err != nil {
		return maskPII(string(trimmed))
	}
	return strings.TrimRight(buf.String(), "\n")
}

// sanitizeJSONValue 递归脱敏 JSON 值：敏感键（任意深度）的值整体掩 ****，
// 其余字符串值做 PII 掩码；数字/布尔等原样。
func sanitizeJSONValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, child := range val {
			if isSensitiveKey(k) {
				out[k] = "****"
				continue
			}
			out[k] = sanitizeJSONValue(child)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, child := range val {
			out[i] = sanitizeJSONValue(child)
		}
		return out
	case string:
		return maskPII(val)
	default:
		return val
	}
}

// truncateRuneSafe 字节上限截断，回退到最后一个合法 UTF-8 边界（≤max 字节）。
func truncateRuneSafe(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// —— 异步批量落库 writer ——

// 异步写参数（brief 钉死）：channel 缓冲 1024；攒批 64 条或 500ms tick；
// 缓冲满丢弃+原子计数+每 256 次告警一条（首条即告警）。
const (
	auditChanBuffer   = 1024
	auditBatchSize    = 64
	auditFlushTick    = 500 * time.Millisecond
	auditDropWarnStep = 256
)

// writer 异步批量落库器：请求侧 record 非阻塞投递（满即丢弃——审计不阻塞
// 请求），后台攒批写库；flush（释放链）排空 channel 落盘后退出。
type writer struct {
	ch       chan Entry
	done     chan struct{} // close 触发排空退出
	exited   chan struct{} // 后台 goroutine 退出信号（flush 等待用）
	closed   sync.Once     // flush 幂等（释放链可能重复调用）
	drops    atomic.Int64
	flushCtx context.Context // flush 写入（close(done) 前）：关停排空路径的落库 ctx
}

func newWriter() *writer {
	return &writer{
		ch:     make(chan Entry, auditChanBuffer),
		done:   make(chan struct{}),
		exited: make(chan struct{}),
	}
}

func (w *writer) start() {
	go w.run()
}

// record 请求侧投递：缓冲满即丢弃并计数，丢弃计数每 256 次告警一条
// （第 1 次即告警、此后每 256 次——限日志噪音）。
func (w *writer) record(e Entry) {
	select {
	case w.ch <- e:
	default:
		if n := w.drops.Add(1); n%auditDropWarnStep == 1 {
			slog.Warn("audit writer: channel full, entry dropped", "dropped", n)
		}
	}
}

func (w *writer) run() {
	defer close(w.exited)

	ticker := time.NewTicker(auditFlushTick)
	defer ticker.Stop()

	batch := make([]Entry, 0, auditBatchSize)
	for {
		select {
		case e := <-w.ch:
			batch = append(batch, e)
			if len(batch) >= auditBatchSize {
				w.persist(context.Background(), batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				w.persist(context.Background(), batch)
				batch = batch[:0]
			}
		case <-w.done:
			// 关停：排空 channel 后落最后一批（不丢已入队条目）——落库 ctx 用
			// flush 传入的释放链 ctx（取消/超时→SaveAudits 失败走丢批路径）
			for {
				select {
				case e := <-w.ch:
					batch = append(batch, e)
					if len(batch) >= auditBatchSize {
						w.persist(w.flushCtx, batch)
						batch = batch[:0]
					}
				default:
					w.persist(w.flushCtx, batch)
					return
				}
			}
		}
	}
}

// flush 进程释放链入口（幂等）：关闭 done 触发后台排空落盘，等待其退出。
// 落库 ctx 用入参（释放链 15s 预算传导至 SaveAudits；取消/超时→SaveAudits
// 失败走既有丢批 error 日志路径——不挂起不 panic，flush 自身恒返回 nil）。
// ctx 经 flushCtx 字段交给 run 的关停排空路径（close(done) 先于其读取，
// channel close 的 happens-before 保证可见性）。
func (w *writer) flush(ctx context.Context) error {
	w.closed.Do(func() {
		w.flushCtx = ctx
		close(w.done)
	})
	<-w.exited
	return nil
}

// persist 批量落库：取不到库或写失败即丢批（审计不因落库故障反压/重试堆积），
// 错误日志保留现场。ctx：周期批量路径 Background（行为不变），关停排空路径
// 为 flush 传入的释放链 ctx（取消→SaveAudits 快速失败→丢批）。后台链路无
// 请求 ctx 可传，用非 Context 日志形态。
func (w *writer) persist(ctx context.Context, entries []Entry) {
	if len(entries) == 0 {
		return
	}
	db, err := global.Database().Get("platform")
	if err != nil {
		slog.Error("audit writer: get db failed, drop batch", "count", len(entries), "err", err)
		return
	}
	if err := auditstore.SaveAudits(ctx, db, entries); err != nil {
		slog.Error("audit writer: save batch failed, drop batch", "count", len(entries), "err", err)
	}
}

// Mount 管理端端口装配入口（adminport setup 闭包调用，每进程一次）：
// Use 采集中间件（必须先于路由注册——gin Use 只对后续注册路由生效，
// adminport 的 setup 闭包先于 Runner 的 registry.Routes 挂载循环执行）+
// 启动异步 writer + 释放链登记 flush（Release 之后注册会 panic——
// Mount 每进程一次，由装配层时序保证）。
func Mount(r *gin.Engine) {
	w := newWriter()
	r.Use(Middleware("admin", w.record))
	w.start()
	global.RegisterRelease(w.flush)
}
