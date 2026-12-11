package task

import (
	"context"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/robfig/cron/v3"
)

func newTestScheduler() *Scheduler {
	execCtx, execCancel := context.WithCancel(context.Background())
	return &Scheduler{
		cron:       cron.New(cron.WithParser(parser), cron.WithChain(cron.Recover(cron.DefaultLogger))),
		entries:    make(map[uint]entryInfo),
		stopCh:     make(chan struct{}),
		stopDone:   make(chan struct{}),
		execCtx:    execCtx,
		execCancel: execCancel,
	}
}

// TestSyncTaskConcurrentSingleEntry 校验并发热更新同一任务只会留下一个可追踪调度条目
func TestSyncTaskConcurrentSingleEntry(t *testing.T) {
	s := newTestScheduler()
	taskModel := &model.Crontab{ID: 1, Status: "enable", CronExpr: "@every 1h"}

	const n = 20
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.SyncTask(taskModel); err != nil {
				t.Errorf("SyncTask: %v", err)
			}
		}()
	}
	wg.Wait()

	if got := len(s.entries); got != 1 {
		t.Fatalf("entries 数 = %d, 期望 1", got)
	}
	if got := len(s.cron.Entries()); got != 1 {
		t.Fatalf("cron entries 数 = %d, 期望 1", got)
	}
}

// TestSyncTaskInvalidExprKeepsExisting 校验非法表达式先校验失败，不会移除已有调度条目
func TestSyncTaskInvalidExprKeepsExisting(t *testing.T) {
	s := newTestScheduler()
	valid := &model.Crontab{ID: 1, Status: "enable", CronExpr: "@every 1h"}
	if err := s.SyncTask(valid); err != nil {
		t.Fatalf("注册有效任务: %v", err)
	}

	invalid := &model.Crontab{ID: 1, Status: "enable", CronExpr: "not-a-cron"}
	if err := s.SyncTask(invalid); err == nil {
		t.Fatal("非法表达式应返回错误")
	}
	if got := len(s.entries); got != 1 {
		t.Fatalf("entries 数 = %d, 期望保留 1", got)
	}
	if got := len(s.cron.Entries()); got != 1 {
		t.Fatalf("cron entries 数 = %d, 期望保留 1", got)
	}
}

// TestStopRejectsNewExecution 校验停止流程后不再登记新执行，停止动作本身可正常收敛
func TestStopRejectsNewExecution(t *testing.T) {
	s := newTestScheduler()
	s.Stop(20 * time.Millisecond)
	if s.beginExecution() {
		t.Fatal("调度器停止后不应再登记新执行")
	}
}

// TestEffectiveTimeout 校验单任务超时覆盖与全局默认值
func TestEffectiveTimeout(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	s := newTestScheduler()

	if got := s.effectiveTimeout(&model.Crontab{Timeout: 7}); got != 7*time.Second {
		t.Fatalf("任务覆盖超时 = %s, 期望 7s", got)
	}
	if got := s.effectiveTimeout(&model.Crontab{}); got != 30*time.Minute {
		t.Fatalf("全局默认超时 = %s, 期望 30m", got)
	}
}

func TestTruncateLogMessageUTF8(t *testing.T) {
	got := truncateLogMessage("你好"+string(make([]byte, 9000)), 100)
	if !utf8.ValidString(got) {
		t.Fatal("截断后的日志消息不是合法 UTF-8")
	}
}
