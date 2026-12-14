// Package task 定时任务调度器：加载数据库中的启用任务，按 cron 表达式调度执行，
// 支持后台变更后热更新调度、立即执行、执行日志落库，
// 多实例部署时通过 PostgreSQL advisory lock 保证同一任务单次只在一个实例执行。
package task

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCrontab "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crontab"

	"github.com/robfig/cron/v3"
)

// Handler 任务处理器，params 为任务配置的 JSON 参数解析结果（未配置时为 nil）
type Handler func(ctx context.Context, params map[string]any) error

// HandlerMeta 任务处理器元数据
type HandlerMeta struct {
	Desc    string  // 处理器描述（供后台界面展示）
	Handler Handler // 处理器实现
}

// 处理器注册表，由各任务实现文件在 init() 中注册
var (
	handlersMu sync.RWMutex
	handlers   = map[string]HandlerMeta{}
)

// RegisterHandler 注册任务处理器，空参数或重复注册会直接 panic（属编程错误，应尽早暴露）
func RegisterHandler(name string, desc string, h Handler) {
	name = strings.TrimSpace(name)
	if name == "" {
		panic("task: 任务处理器名称不能为空")
	}
	if h == nil {
		panic(fmt.Sprintf("task: 任务处理器 %q 不能为空", name))
	}

	handlersMu.Lock()
	defer handlersMu.Unlock()
	if _, exists := handlers[name]; exists {
		panic(fmt.Sprintf("task: 任务处理器 %q 重复注册", name))
	}
	handlers[name] = HandlerMeta{Desc: desc, Handler: h}
}

// Handlers 返回全部已注册任务处理器（供后台界面渲染可选列表）
func Handlers() map[string]HandlerMeta {
	handlersMu.RLock()
	defer handlersMu.RUnlock()
	out := make(map[string]HandlerMeta, len(handlers))
	for k, v := range handlers {
		out[k] = v
	}
	return out
}

// lookupHandler 查找任务处理器
func lookupHandler(name string) (HandlerMeta, bool) {
	handlersMu.RLock()
	defer handlersMu.RUnlock()
	meta, ok := handlers[name]
	return meta, ok
}

// ==================== 代码定义任务 ====================

// Job 代码定义的定时任务：serve 启动时 upsert 入库，定义字段以代码为准，启停状态以数据库为准
type Job struct {
	Name     string         // 任务标识（同时作为处理器注册键，全局唯一）
	Title    string         // 任务标题
	CronExpr string         // cron 表达式
	Params   map[string]any // 任务参数（入库序列化为 JSON，可为 nil）
	Remark   string         // 备注（可为空）
	Status   string         // 首次入库的默认状态，缺省 enable；此后以数据库为准
	Timeout  int            // 执行超时时间（秒），0 表示继承全局默认；仅首次插入生效，此后以后台配置为准
	Handler  Handler        // 处理器实现

	paramsJSON string // 注册时预序列化的不可变 JSON 字符串
}

// 代码定义任务注册表，由各任务实现文件在 init() 中注册
var (
	codeJobsMu sync.RWMutex
	codeJobs   = map[string]Job{}
)

// RegisterJob 注册代码定义的定时任务。
// 重名、cron 表达式非法、参数无法序列化等属编程错误，直接 panic 尽早暴露
func RegisterJob(j Job) {
	j.Name = strings.TrimSpace(j.Name)
	j.Title = strings.TrimSpace(j.Title)
	j.CronExpr = strings.TrimSpace(j.CronExpr)
	if j.Name == "" || j.Title == "" || j.CronExpr == "" || j.Handler == nil {
		panic(fmt.Sprintf("task: 代码任务 %q 注册信息不完整（Name/Title/CronExpr/Handler 均必填）", j.Name))
	}
	if err := ValidateExpr(j.CronExpr); err != nil {
		panic(fmt.Sprintf("task: 代码任务 %q cron 表达式非法: %v", j.Name, err))
	}
	if j.Params != nil {
		b, err := json.Marshal(j.Params)
		if err != nil {
			panic(fmt.Sprintf("task: 代码任务 %q 参数无法序列化为 JSON: %v", j.Name, err))
		}
		j.paramsJSON = string(b)
	}
	if j.Status == "" {
		j.Status = "enable"
	}
	if j.Status != "enable" && j.Status != "disable" {
		panic(fmt.Sprintf("task: 代码任务 %q Status 仅支持 enable/disable", j.Name))
	}
	if j.Timeout < 0 || j.Timeout > math.MaxInt32 {
		panic(fmt.Sprintf("task: 代码任务 %q Timeout 超出有效范围", j.Name))
	}

	codeJobsMu.Lock()
	if _, exists := codeJobs[j.Name]; exists {
		codeJobsMu.Unlock()
		panic(fmt.Sprintf("task: 代码任务 %q 重复注册", j.Name))
	}
	codeJobs[j.Name] = j
	codeJobsMu.Unlock()

	// 同步注册处理器（描述用任务标题），供后台下拉与执行查找（锁外调用避免锁嵌套）
	RegisterHandler(j.Name, j.Title, j.Handler)
}

// IsCodeJob 判断任务标识是否为当前代码注册表中定义的任务
func IsCodeJob(name string) bool {
	codeJobsMu.RLock()
	defer codeJobsMu.RUnlock()
	_, ok := codeJobs[strings.TrimSpace(name)]
	return ok
}

// snapshotCodeJobs 返回代码任务注册表副本
func snapshotCodeJobs() map[string]Job {
	codeJobsMu.RLock()
	defer codeJobsMu.RUnlock()
	out := make(map[string]Job, len(codeJobs))
	for k, v := range codeJobs {
		out[k] = v
	}
	return out
}

// orphanGracePeriod 孤儿代码任务自动禁用宽限期：
// 滚动发布窗口内若老版本实例重启，新版本刚写入（UpdatedAt 较新）的代码任务不会被老实例误禁用
const orphanGracePeriod = 10 * time.Minute

// syncCodeJobs 启动时将代码定义的任务同步入库：
// 1. 逐任务 upsert（按 name 唯一键），定义字段以代码为准覆盖，status 仅首次插入生效
// 2. 已从代码中移除且超过宽限期的任务（库中 source=code 但不在注册表）自动置为禁用，保留行与执行日志
func syncCodeJobs(ctx context.Context) error {
	repo := repoCrontab.NewCrontabRepository()
	jobs := snapshotCodeJobs()

	for _, j := range jobs {
		record := &model.Crontab{
			Name:     j.Name,
			Title:    j.Title,
			Handler:  j.Name,
			CronExpr: j.CronExpr,
			Status:   j.Status,
			Timeout:  j.Timeout,
			Source:   "code",
		}
		if j.paramsJSON != "" {
			s := j.paramsJSON
			record.Params = &s
		}
		if j.Remark != "" {
			remark := j.Remark
			record.Remark = &remark
		}
		if err := repo.UpsertCodeJob(ctx, record); err != nil {
			return fmt.Errorf("同步代码任务 %q: %w", j.Name, err)
		}
	}

	rows, err := repo.ListBySource(ctx, "code")
	if err != nil {
		return fmt.Errorf("查询代码任务: %w", err)
	}
	now := time.Now()
	orphans := make([]uint, 0)
	names := make([]string, 0)
	for _, row := range rows {
		if _, ok := jobs[row.Name]; ok || row.Status == "disable" {
			continue
		}
		if row.UpdatedAt != nil && now.Sub(*row.UpdatedAt) < orphanGracePeriod {
			slog.Warn("发现未在当前实例注册的代码任务，因最近刚更新（可能处于滚动发布窗口）暂不自动禁用", "component", "task", "name", row.Name)
			continue
		}
		orphans = append(orphans, row.ID)
		names = append(names, row.Name)
	}
	if len(orphans) > 0 {
		if err := repo.DisableByIDs(ctx, orphans); err != nil {
			return fmt.Errorf("禁用已移除的代码任务: %w", err)
		}
		slog.Info("任务已从代码中移除，自动禁用", "component", "task", "count", len(orphans), "names", names)
	}
	return nil
}

// ==================== cron 表达式解析 ====================

// parser 秒位可选的 cron 解析器，同时兼容标准 5 段（分）与 6 段（秒）表达式及 @daily 等描述符
var parser = cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// ValidateExpr 校验 cron 表达式合法性
func ValidateExpr(expr string) error {
	_, err := parser.Parse(expr)
	return err
}

// ==================== 调度器 ====================

// advisoryLockNamespace advisory lock 命名空间（与任务 ID 组合为单参数 bigint 锁键）
const advisoryLockNamespace uint32 = 20261210

// entryInfo 调度条目信息，cronExpr 用于重同步时比对表达式是否变更
type entryInfo struct {
	entryID  cron.EntryID
	cronExpr string
}

// Scheduler 定时任务调度器
type Scheduler struct {
	cron     *cron.Cron
	mu       sync.Mutex
	entries  map[uint]entryInfo // 任务ID → 调度条目
	started  bool
	stopping bool

	stopCh     chan struct{}
	stopOnce   sync.Once
	stopDone   chan struct{}
	execCtx    context.Context
	execCancel context.CancelFunc
	execWg     sync.WaitGroup
	resyncWg   sync.WaitGroup
	runningNow sync.Map // 手动 RunNow 进程内防重入标记：taskID -> struct{}
}

var (
	instance *Scheduler
	once     sync.Once
)

func newCronWithLocation(loc *time.Location) *cron.Cron {
	if loc == nil {
		loc = time.Local
	}
	// WithChain 的 Recover 兜底任务 panic，避免单任务 panic 拖垮整个调度循环
	return cron.New(
		cron.WithLocation(loc),
		cron.WithParser(parser),
		cron.WithChain(cron.Recover(cron.DefaultLogger)),
	)
}

// Manager 返回全局调度器实例
func Manager() *Scheduler {
	once.Do(func() {
		execCtx, execCancel := context.WithCancel(context.Background())
		instance = &Scheduler{
			cron:       newCronWithLocation(time.Local),
			entries:    make(map[uint]entryInfo),
			stopCh:     make(chan struct{}),
			stopDone:   make(chan struct{}),
			execCtx:    execCtx,
			execCancel: execCancel,
		}
	})
	return instance
}

// cronEntryJob 调度条目执行体，仅捕获所属调度器与任务 ID，执行时回读数据库取最新配置
type cronEntryJob struct {
	s  *Scheduler
	id uint
}

func (j cronEntryJob) Run() {
	j.s.execute(j.id, false)
}

// Start 加载全部启用状态的任务并启动调度器（幂等，重复调用无副作用）
func (s *Scheduler) Start() error {
	loc := time.Local
	if config.Initialized() && config.Get().App.Timezone != "" {
		if loaded, err := time.LoadLocation(config.Get().App.Timezone); err == nil {
			loc = loaded
		}
	}

	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	if s.stopping {
		s.mu.Unlock()
		return fmt.Errorf("定时任务调度器已停止，无法重启")
	}
	// 启动时按生效时区重建 cron 实例，避免 Manager() 提前调用捕获 UTC 时区
	s.cron = newCronWithLocation(loc)
	s.entries = make(map[uint]entryInfo)
	s.started = true
	s.mu.Unlock()

	resetStarted := func() {
		s.mu.Lock()
		s.started = false
		s.mu.Unlock()
	}
	if err := syncCodeJobs(s.execCtx); err != nil {
		resetStarted()
		return fmt.Errorf("同步代码定义任务: %w", err)
	}

	tasks, err := repoCrontab.NewCrontabRepository().ListEnabled(s.execCtx)
	if err != nil {
		resetStarted()
		return fmt.Errorf("加载定时任务: %w", err)
	}
	for i := range tasks {
		if err := s.SyncTask(&tasks[i]); err != nil {
			slog.Error("注册任务失败", "component", "task", "name", tasks[i].Name, "id", tasks[i].ID, "error", err)
		}
	}

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil
	}
	s.cron.Start()
	s.resyncWg.Add(1)
	go func() {
		defer s.resyncWg.Done()
		s.resyncLoop(resyncInterval)
	}()
	s.mu.Unlock()

	slog.Info("定时任务调度器已启动", "component", "task", "count", len(tasks))
	return nil
}

// Stop 停止调度器：停止新增调度与重同步，并严格在 timeout 预算内等待执行中任务完成与取消收尾
func (s *Scheduler) Stop(timeout time.Duration) {
	s.stopOnce.Do(func() {
		go func() {
			s.stop(timeout)
			close(s.stopDone)
		}()
	})
	<-s.stopDone
}

func (s *Scheduler) stop(timeout time.Duration) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	s.mu.Lock()
	s.started = false
	s.stopping = true
	close(s.stopCh)
	c := s.cron
	s.mu.Unlock()

	// cron.Stop 只停止后续调度；执行统一由 execWg 跟踪（包含 RunNow 手动执行）
	c.Stop()

	done := make(chan struct{})
	go func() {
		s.execWg.Wait()
		close(done)
	}()

	// 将总预算拆分为自然等待 + 取消收尾两段，严格保证总等待时间不超过 timeout
	grace := min(2*time.Second, timeout/5)
	if grace <= 0 {
		grace = timeout / 2
	}
	waitBudget := timeout - grace

	timer := time.NewTimer(waitBudget)
	select {
	case <-done:
		// 所有任务已自然完成
	case <-timer.C:
		slog.Warn("等待任务执行完成超时，取消执行上下文并预留收尾时间", "component", "task", "wait_budget", waitBudget.String(), "grace", grace.String())
		s.execCancel()
		graceTimer := time.NewTimer(grace)
		select {
		case <-done:
		case <-graceTimer.C:
			slog.Warn("仍有任务未响应取消，停止流程继续返回", "component", "task")
		}
		graceTimer.Stop()
	}
	timer.Stop()
	s.execCancel()
	s.resyncWg.Wait()
}

// resyncInterval 重同步周期：跨实例的任务变更（其它实例上的增删改）最长在该周期内收敛
const resyncInterval = time.Minute

// resyncLoop 周期性与数据库重同步调度条目
// 后台增删改的热更新只作用于接收请求的实例，多实例部署时其余实例依靠重同步最终一致；
// 单实例下该同步为空转，成本可忽略
func (s *Scheduler) resyncLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := s.resync(); err != nil && s.execCtx.Err() == nil {
				slog.Error("重同步任务失败", "component", "task", "error", err)
			}
		case <-s.stopCh:
			return
		}
	}
}

// resync 以数据库启用任务为准 reconcile 调度条目：新增缺失的、移除多余的、更新表达式变更的
func (s *Scheduler) resync() error {
	tasks, err := repoCrontab.NewCrontabRepository().ListEnabled(s.execCtx)
	if err != nil {
		return err
	}

	active := make(map[uint]string, len(tasks))
	for i := range tasks {
		active[tasks[i].ID] = tasks[i].CronExpr
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil
	}
	// 移除已删除、已禁用或表达式已变更的任务
	for id, entry := range s.entries {
		if expr, ok := active[id]; !ok || expr != entry.cronExpr {
			s.removeEntryLocked(id)
		}
	}
	// 注册缺失的条目（新任务或表达式已变更的任务）
	for id, expr := range active {
		if _, ok := s.entries[id]; ok {
			continue
		}
		entryID, err := s.cron.AddJob(expr, cronEntryJob{s: s, id: id})
		if err != nil {
			slog.Error("重同步注册任务失败", "component", "task", "id", id, "error", err)
			continue
		}
		s.entries[id] = entryInfo{entryID: entryID, cronExpr: expr}
	}
	return nil
}

// SyncTask 热更新单个任务的调度条目：存在则先移除，启用状态再重新注册（后台增删改后调用）
func (s *Scheduler) SyncTask(t *model.Crontab) error {
	if t == nil {
		return fmt.Errorf("任务不能为空")
	}
	// 先校验再移除旧条目，避免非法表达式把原本可用的调度条目破坏掉
	if t.Status == "enable" {
		if err := ValidateExpr(t.CronExpr); err != nil {
			return fmt.Errorf("cron 表达式错误: %w", err)
		}
	}

	// remove + add + entries 更新必须在同一把锁内完成，避免并发更新产生无法追踪的幽灵 entry
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil
	}
	s.removeEntryLocked(t.ID)
	if t.Status != "enable" {
		return nil
	}

	entryID, err := s.cron.AddJob(t.CronExpr, cronEntryJob{s: s, id: t.ID})
	if err != nil {
		return fmt.Errorf("cron 表达式错误: %w", err)
	}
	s.entries[t.ID] = entryInfo{entryID: entryID, cronExpr: t.CronExpr}
	return nil
}

// RemoveEntry 移除单个任务的调度条目（任务删除或禁用时调用）
func (s *Scheduler) RemoveEntry(id uint) {
	s.mu.Lock()
	s.removeEntryLocked(id)
	s.mu.Unlock()
}

// removeEntryLocked 移除单个任务的调度条目（调用方必须持有 s.mu）
func (s *Scheduler) removeEntryLocked(id uint) {
	entry, ok := s.entries[id]
	delete(s.entries, id)
	if ok {
		s.cron.Remove(entry.entryID)
	}
}

// RunNow 立即执行一次任务（异步，跳过启用状态检查，受进程内防重入与多实例互斥锁双重约束）
func (s *Scheduler) RunNow(id uint) {
	if _, loaded := s.runningNow.LoadOrStore(id, struct{}{}); loaded {
		slog.Warn("任务已有手动执行在进行中，忽略重复触发", "component", "task", "id", id)
		return
	}
	go func() {
		defer s.runningNow.Delete(id)
		s.execute(id, true)
	}()
}

// beginExecution 登记一次执行；停止流程开始后拒绝新执行，保证 execWg 可收敛
func (s *Scheduler) beginExecution() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return false
	}
	s.execWg.Add(1)
	return true
}

// execute 执行单个任务：回读最新配置 → 多实例互斥锁 → 校验处理器与参数 → 调用处理器 → 日志落库
// force 为 true 时跳过启用状态检查（立即执行场景）
func (s *Scheduler) execute(id uint, force bool) {
	if !s.beginExecution() {
		return
	}
	defer s.execWg.Done()

	ctx := s.execCtx
	repo := repoCrontab.NewCrontabRepository()
	logRepo := repoCrontab.NewCrontabLogRepository()

	// 回读最新任务配置（走主库避免读写分离延迟）；任务已删除则直接跳过
	t, err := repo.FindByIDWrite(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("查询任务失败", "component", "task", "id", id, "error", err)
		}
		return
	}
	if t == nil {
		return
	}
	if !force && t.Status != "enable" {
		return
	}

	// 多实例互斥：使用父 ctx 加锁（内部自带 5s 超时），不占用任务业务超时预算；
	// 放在 lookupHandler 之前避免多实例对未注册处理器重复落失败日志
	unlock, locked, err := tryAdvisoryLock(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("任务获取执行锁失败", "component", "task", "name", t.Name, "id", id, "error", err)
		}
		return
	}
	if !locked {
		if force {
			slog.Warn("手动触发任务跳过：其它执行正在进行中", "component", "task", "name", t.Name, "id", id)
		}
		return
	}
	defer unlock()

	meta, ok := lookupHandler(t.Handler)
	if !ok {
		s.writeLog(ctx, logRepo, repo, t, time.Now(), 0, "fail", fmt.Sprintf("任务处理器 %q 未注册", t.Handler))
		return
	}

	// 解析任务参数
	var params map[string]any
	if t.Params != nil && strings.TrimSpace(*t.Params) != "" {
		if err := json.Unmarshal([]byte(*t.Params), &params); err != nil {
			s.writeLog(ctx, logRepo, repo, t, time.Now(), 0, "fail", "任务参数 JSON 解析失败: "+err.Error())
			return
		}
	}

	execCtx := ctx
	cancel := context.CancelFunc(func() {})
	if timeout := s.effectiveTimeout(t); timeout > 0 {
		execCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()

	startedAt := time.Now()
	status := "success"
	message := ""

	// 手动 recover 而非依赖 cron Recover 链：立即执行不走 cron 调度循环，且此处需要捕获 panic 写入执行日志
	func() {
		defer func() {
			if r := recover(); r != nil {
				status = "fail"
				message = fmt.Sprintf("panic: %v\n%s", r, debug.Stack())
			}
		}()
		if err := meta.Handler(execCtx, params); err != nil {
			status = "fail"
			message = err.Error()
		}
	}()

	duration := time.Since(startedAt).Milliseconds()
	s.writeLog(execCtx, logRepo, repo, t, startedAt, duration, status, message)
}

// effectiveTimeout 计算任务生效超时时间；任务 timeout<=0 时继承全局 cron.timeout，二者均<=0 则不限制
func (s *Scheduler) effectiveTimeout(t *model.Crontab) time.Duration {
	defaultSeconds := 0
	if config.Initialized() {
		defaultSeconds = config.Get().Cron.Timeout
	}
	return computeEffectiveTimeout(t.Timeout, defaultSeconds)
}

// computeEffectiveTimeout 纯函数计算生效超时（便于单测隔离，不受本地 .env.yaml 影响）
func computeEffectiveTimeout(taskTimeout int, defaultTimeout int) time.Duration {
	seconds := taskTimeout
	if seconds <= 0 {
		seconds = defaultTimeout
	}
	if seconds <= 0 {
		return 0
	}
	if seconds > math.MaxInt32 {
		seconds = math.MaxInt32
	}
	return time.Duration(seconds) * time.Second
}

// writeLog 写入执行日志并更新任务上次执行时间
func (s *Scheduler) writeLog(ctx context.Context, logRepo *repoCrontab.CrontabLogRepository, repo *repoCrontab.CrontabRepository, t *model.Crontab, startedAt time.Time, duration int64, status string, message string) {
	message = truncateLogMessage(message, 8192)
	var msg *string
	if message != "" {
		msg = &message
	}

	// 执行上下文可能已因超时/停机被取消；日志落库使用不受执行取消影响的短超时上下文
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	now := time.Now()
	record := &model.CrontabLog{
		CrontabID:   t.ID,
		CrontabName: t.Name,
		Status:      status,
		Message:     msg,
		Duration:    duration,
		StartedAt:   &startedAt,
		CreatedAt:   &now,
	}
	if err := logRepo.Save(writeCtx, record); err != nil {
		slog.Error("任务执行日志入库失败", "component", "task", "name", t.Name, "id", t.ID, "error", err)
	}
	if err := repo.UpdateLastRunAt(writeCtx, t.ID, startedAt); err != nil {
		slog.Error("任务更新上次执行时间失败", "component", "task", "name", t.Name, "id", t.ID, "error", err)
	}
}

// truncateLogMessage 截断过长日志消息，并避免截断在 UTF-8 字符中间
func truncateLogMessage(message string, limit int) string {
	if len(message) <= limit {
		return message
	}
	end := limit
	for end > 0 && !utf8.RuneStart(message[end]) {
		end--
	}
	return message[:end] + "..."
}

// advisoryLockKey 生成单参数 PostgreSQL bigint advisory lock 键
// 常规 uint32 范围内 ID 组合命名空间保证绝对无碰撞；超出 uint32 时回退 64 位 FNV-1a 哈希
func advisoryLockKey(crontabID uint) int64 {
	if uint64(crontabID) <= math.MaxUint32 {
		return (int64(advisoryLockNamespace) << 32) | int64(uint32(crontabID))
	}
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "aigo:crontab:%d:%d", advisoryLockNamespace, crontabID)
	return int64(h.Sum64())
}

// discardConn 标记底层连接为坏连接并关闭，促使 database/sql 物理断开该会话连接而非归还池中，
// 利用 PostgreSQL 会话断开自动释放全部 session advisory lock 防止锁泄漏
func discardConn(conn *sql.Conn) {
	_ = conn.Raw(func(any) error {
		return driver.ErrBadConn
	})
	_ = conn.Close()
}

// tryAdvisoryLock 尝试获取任务级 PostgreSQL advisory lock（会话锁）
// 返回解锁函数与是否加锁成功；锁随专用连接持有，解锁函数同时释放连接
func tryAdvisoryLock(ctx context.Context, crontabID uint) (unlock func(), locked bool, err error) {
	noop := func() {}

	sqlDB, err := database.DB().DB()
	if err != nil {
		return noop, false, fmt.Errorf("获取 sql.DB: %w", err)
	}

	// 避免数据库故障时在取连接或加锁查询上无限阻塞
	lockCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// advisory lock 是会话级锁，必须持专用连接执行加锁/解锁，否则连接归还池后锁即释放
	conn, err := sqlDB.Conn(lockCtx)
	if err != nil {
		return noop, false, fmt.Errorf("获取专用连接: %w", err)
	}

	key := advisoryLockKey(crontabID)
	if err := conn.QueryRowContext(lockCtx, "SELECT pg_try_advisory_lock($1)", key).Scan(&locked); err != nil {
		// 若服务端已执行加锁成功但客户端刚好超时，直接放回连接池会泄漏会话锁；必须销毁物理连接
		discardConn(conn)
		return noop, false, fmt.Errorf("尝试加锁: %w", err)
	}
	if !locked {
		// 未拿到锁正常归还专用连接，避免任务重叠/多实例竞争泄漏连接池连接
		_ = conn.Close()
		return noop, false, nil
	}

	unlock = func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var released bool
		if err := conn.QueryRowContext(unlockCtx, "SELECT pg_advisory_unlock($1)", key).Scan(&released); err != nil {
			slog.Error("释放任务执行锁失败，销毁物理连接兜底", "component", "task", "id", crontabID, "error", err)
			discardConn(conn)
			return
		}
		if !released {
			slog.Warn("任务执行锁未处于持有状态，销毁物理连接避免异常复用", "component", "task", "id", crontabID)
			discardConn(conn)
			return
		}
		_ = conn.Close()
	}
	return unlock, true, nil
}
