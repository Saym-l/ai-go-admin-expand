// Package task 定时任务调度器：加载数据库中的启用任务，按 cron 表达式调度执行，
// 支持后台变更后热更新调度、立即执行、执行日志落库，
// 多实例部署时通过 PostgreSQL advisory lock 保证同一任务单次只在一个实例执行。
package task

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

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

// RegisterHandler 注册任务处理器，重复注册同名处理器会直接 panic（属编程错误，应尽早暴露）
func RegisterHandler(name string, desc string, h Handler) {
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
	Handler  Handler        // 处理器实现
}

// 代码定义任务注册表，由各任务实现文件在 init() 中注册
var (
	codeJobsMu sync.RWMutex
	codeJobs   = map[string]Job{}
)

// RegisterJob 注册代码定义的定时任务。
// 重名、cron 表达式非法、参数无法序列化等属编程错误，直接 panic 尽早暴露
func RegisterJob(j Job) {
	if j.Name == "" || j.Title == "" || j.CronExpr == "" || j.Handler == nil {
		panic(fmt.Sprintf("task: 代码任务 %q 注册信息不完整（Name/Title/CronExpr/Handler 均必填）", j.Name))
	}
	if err := ValidateExpr(j.CronExpr); err != nil {
		panic(fmt.Sprintf("task: 代码任务 %q cron 表达式非法: %v", j.Name, err))
	}
	if j.Params != nil {
		if _, err := json.Marshal(j.Params); err != nil {
			panic(fmt.Sprintf("task: 代码任务 %q 参数无法序列化为 JSON: %v", j.Name, err))
		}
	}
	if j.Status == "" {
		j.Status = "enable"
	}
	if j.Status != "enable" && j.Status != "disable" {
		panic(fmt.Sprintf("task: 代码任务 %q Status 仅支持 enable/disable", j.Name))
	}

	codeJobsMu.Lock()
	defer codeJobsMu.Unlock()
	if _, exists := codeJobs[j.Name]; exists {
		panic(fmt.Sprintf("task: 代码任务 %q 重复注册", j.Name))
	}
	codeJobs[j.Name] = j

	// 同步注册处理器（描述用任务标题），供后台下拉与执行查找
	RegisterHandler(j.Name, j.Title, j.Handler)
}

// IsCodeJob 判断任务标识是否为代码定义的任务
func IsCodeJob(name string) bool {
	codeJobsMu.RLock()
	defer codeJobsMu.RUnlock()
	_, ok := codeJobs[name]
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

// syncCodeJobs 启动时将代码定义的任务同步入库：
// 1. 逐任务 upsert（按 name 唯一键），定义字段以代码为准覆盖，status 仅首次插入生效
// 2. 已从代码中移除的任务（库中 source=code 但不在注册表）自动置为禁用，保留行与执行日志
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
			Source:   "code",
		}
		if j.Params != nil {
			b, _ := json.Marshal(j.Params)
			s := string(b)
			record.Params = &s
		}
		if j.Remark != "" {
			record.Remark = &j.Remark
		}
		if err := repo.UpsertCodeJob(ctx, record); err != nil {
			return fmt.Errorf("同步代码任务 %q: %w", j.Name, err)
		}
	}

	rows, err := repo.ListBySource(ctx, "code")
	if err != nil {
		return fmt.Errorf("查询代码任务: %w", err)
	}
	orphans := make([]uint, 0)
	names := make([]string, 0)
	for _, row := range rows {
		if _, ok := jobs[row.Name]; !ok && row.Status != "disable" {
			orphans = append(orphans, row.ID)
			names = append(names, row.Name)
		}
	}
	if len(orphans) > 0 {
		if err := repo.DisableByIDs(ctx, orphans); err != nil {
			return fmt.Errorf("禁用已移除的代码任务: %w", err)
		}
		log.Printf("[task] %d 个任务已从代码中移除，自动禁用: %v", len(orphans), names)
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

// advisoryLockNamespace advisory lock 的命名空间（锁 key 为 (namespace, 任务ID)），避免与其它应用锁冲突
const advisoryLockNamespace = 20261210

// entryInfo 调度条目信息，cronExpr 用于重同步时比对表达式是否变更
type entryInfo struct {
	entryID  cron.EntryID
	cronExpr string
}

// Scheduler 定时任务调度器
type Scheduler struct {
	cron    *cron.Cron
	mu      sync.Mutex
	entries map[uint]entryInfo // 任务ID → 调度条目
	started bool
}

var (
	instance *Scheduler
	once     sync.Once
)

// Manager 返回全局调度器实例
func Manager() *Scheduler {
	once.Do(func() {
		// WithChain 的 Recover 兜底任务 panic，避免单任务 panic 拖垮整个调度循环
		instance = &Scheduler{
			cron:    cron.New(cron.WithParser(parser), cron.WithChain(cron.Recover(cron.DefaultLogger))),
			entries: make(map[uint]entryInfo),
		}
	})
	return instance
}

// cronEntryJob 调度条目执行体，仅捕获任务 ID，执行时回读数据库取最新配置
type cronEntryJob struct{ id uint }

func (j cronEntryJob) Run() {
	Manager().execute(j.id, false)
}

// Start 加载全部启用状态的任务并启动调度器（幂等，重复调用无副作用）
func (s *Scheduler) Start() error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = true
	s.mu.Unlock()

	if err := syncCodeJobs(context.Background()); err != nil {
		return fmt.Errorf("同步代码定义任务: %w", err)
	}

	tasks, err := repoCrontab.NewCrontabRepository().ListEnabled(context.Background())
	if err != nil {
		return fmt.Errorf("加载定时任务: %w", err)
	}
	for i := range tasks {
		if err := s.SyncTask(&tasks[i]); err != nil {
			log.Printf("[task] 注册任务 %s(%d) 失败: %v", tasks[i].Name, tasks[i].ID, err)
		}
	}

	s.cron.Start()
	go s.resyncLoop(resyncInterval)
	log.Printf("[task] 定时任务调度器已启动，加载任务 %d 个", len(tasks))
	return nil
}

// resyncInterval 重同步周期：跨实例的任务变更（其它实例上的增删改）最长在该周期内收敛
const resyncInterval = time.Minute

// resyncLoop 周期性与数据库重同步调度条目
// 后台增删改的热更新只作用于接收请求的实例，多实例部署时其余实例依靠重同步最终一致；
// 单实例下该同步为空转，成本可忽略
func (s *Scheduler) resyncLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if err := s.resync(); err != nil {
			log.Printf("[task] 重同步任务失败: %v", err)
		}
	}
}

// resync 以数据库启用任务为准 reconcile 调度条目：新增缺失的、移除多余的、更新表达式变更的
func (s *Scheduler) resync() error {
	tasks, err := repoCrontab.NewCrontabRepository().ListEnabled(context.Background())
	if err != nil {
		return err
	}

	active := make(map[uint]string, len(tasks))
	for i := range tasks {
		active[tasks[i].ID] = tasks[i].CronExpr
	}

	s.mu.Lock()
	// 移除已删除或已禁用的任务
	for id, entry := range s.entries {
		if expr, ok := active[id]; !ok {
			s.cron.Remove(entry.entryID)
			delete(s.entries, id)
		} else if expr != entry.cronExpr {
			// 表达式变更的条目先移除，下方重新注册
			s.cron.Remove(entry.entryID)
			delete(s.entries, id)
		}
	}
	// 注册缺失的条目（新任务或表达式已变更的任务）
	pending := make(map[uint]cron.EntryID)
	for id, expr := range active {
		if _, ok := s.entries[id]; ok {
			continue
		}
		entryID, err := s.cron.AddJob(expr, cronEntryJob{id: id})
		if err != nil {
			log.Printf("[task] 重同步注册任务(%d)失败: %v", id, err)
			continue
		}
		pending[id] = entryID
	}
	for id, entryID := range pending {
		s.entries[id] = entryInfo{entryID: entryID, cronExpr: active[id]}
	}
	s.mu.Unlock()
	return nil
}

// SyncTask 热更新单个任务的调度条目：存在则先移除，启用状态再重新注册（后台增删改后调用）
func (s *Scheduler) SyncTask(t *model.Crontab) error {
	s.RemoveEntry(t.ID)
	if t.Status != "enable" {
		return nil
	}

	entryID, err := s.cron.AddJob(t.CronExpr, cronEntryJob{id: t.ID})
	if err != nil {
		return fmt.Errorf("cron 表达式错误: %w", err)
	}

	s.mu.Lock()
	s.entries[t.ID] = entryInfo{entryID: entryID, cronExpr: t.CronExpr}
	s.mu.Unlock()
	return nil
}

// RemoveEntry 移除单个任务的调度条目（任务删除或禁用时调用）
func (s *Scheduler) RemoveEntry(id uint) {
	s.mu.Lock()
	entry, ok := s.entries[id]
	delete(s.entries, id)
	s.mu.Unlock()
	if ok {
		s.cron.Remove(entry.entryID)
	}
}

// RunNow 立即执行一次任务（异步，跳过启用状态检查，但仍受多实例互斥锁约束）
func (s *Scheduler) RunNow(id uint) {
	go s.execute(id, true)
}

// execute 执行单个任务：回读最新配置 → 多实例互斥锁 → 调用处理器 → 执行日志落库 + 更新上次执行时间
// force 为 true 时跳过启用状态检查（立即执行场景）
func (s *Scheduler) execute(id uint, force bool) {
	ctx := context.Background()
	repo := repoCrontab.NewCrontabRepository()
	logRepo := repoCrontab.NewCrontabLogRepository()

	// 回读最新任务配置，保证处理器键、cron 参数均为最新；任务已删除则直接跳过
	t, err := repo.FindByID(ctx, id)
	if err != nil || t == nil {
		return
	}
	if !force && t.Status != "enable" {
		return
	}

	meta, ok := lookupHandler(t.Handler)
	if !ok {
		s.writeLog(ctx, logRepo, repo, t, time.Now(), 0, "fail", fmt.Sprintf("任务处理器 %q 未注册", t.Handler))
		return
	}

	// 多实例互斥：拿不到锁说明其它实例（或本实例上一次未结束的执行）正在运行，直接跳过
	unlock, locked, err := tryAdvisoryLock(ctx, id)
	if err != nil {
		log.Printf("[task] 任务 %s(%d) 获取执行锁失败: %v", t.Name, id, err)
		return
	}
	if !locked {
		return
	}
	defer unlock()

	// 解析任务参数
	var params map[string]any
	if t.Params != nil && *t.Params != "" {
		if err := json.Unmarshal([]byte(*t.Params), &params); err != nil {
			s.writeLog(ctx, logRepo, repo, t, time.Now(), 0, "fail", "任务参数 JSON 解析失败: "+err.Error())
			return
		}
	}

	startedAt := time.Now()
	status := "success"
	message := ""

	// 手动 recover 而非依赖 cron Recover 链：立即执行不走 cron 调度循环，且此处需要捕获 panic 写入执行日志
	func() {
		defer func() {
			if r := recover(); r != nil {
				status = "fail"
				message = fmt.Sprintf("panic: %v", r)
			}
		}()
		if err := meta.Handler(ctx, params); err != nil {
			status = "fail"
			message = err.Error()
		}
	}()

	duration := time.Since(startedAt).Milliseconds()
	s.writeLog(ctx, logRepo, repo, t, startedAt, duration, status, message)
}

// writeLog 写入执行日志并更新任务上次执行时间
func (s *Scheduler) writeLog(ctx context.Context, logRepo *repoCrontab.CrontabLogRepository, repo *repoCrontab.CrontabRepository, t *model.Crontab, startedAt time.Time, duration int64, status string, message string) {
	var msg *string
	if message != "" {
		msg = &message
	}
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
	if err := logRepo.Save(ctx, record); err != nil {
		log.Printf("[task] 任务 %s(%d) 执行日志入库失败: %v", t.Name, t.ID, err)
	}
	if err := repo.UpdateLastRunAt(ctx, t.ID, startedAt); err != nil {
		log.Printf("[task] 任务 %s(%d) 更新上次执行时间失败: %v", t.Name, t.ID, err)
	}
}

// tryAdvisoryLock 尝试获取任务级 PostgreSQL advisory lock（会话锁）
// 返回解锁函数与是否加锁成功；锁随专用连接持有，解锁函数同时释放连接
func tryAdvisoryLock(ctx context.Context, crontabID uint) (unlock func(), locked bool, err error) {
	noop := func() {}

	sqlDB, err := database.DB().DB()
	if err != nil {
		return noop, false, fmt.Errorf("获取 sql.DB: %w", err)
	}

	// advisory lock 是会话级锁，必须持专用连接执行加锁/解锁，否则连接归还池后锁即释放
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return noop, false, fmt.Errorf("获取专用连接: %w", err)
	}

	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1, $2)", advisoryLockNamespace, int64(crontabID)).Scan(&locked); err != nil {
		_ = conn.Close()
		return noop, false, fmt.Errorf("尝试加锁: %w", err)
	}

	unlock = func() {
		if _, err := conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1, $2)", advisoryLockNamespace, int64(crontabID)); err != nil {
			log.Printf("[task] 释放任务 %d 执行锁失败: %v", crontabID, err)
		}
		_ = conn.Close()
	}
	return unlock, locked, nil
}
