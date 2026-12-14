package task

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

func newTestScheduler() *Scheduler {
	execCtx, execCancel := context.WithCancel(context.Background())
	return &Scheduler{
		cron:       newCronWithLocation(time.Local),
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

// TestStopRejectsNewExecution 校验停止流程后不再登记新执行，且 SyncTask 不再注册条目
func TestStopRejectsNewExecution(t *testing.T) {
	s := newTestScheduler()
	s.Stop(20 * time.Millisecond)
	if s.beginExecution() {
		t.Fatal("调度器停止后不应再登记新执行")
	}
	if err := s.SyncTask(&model.Crontab{ID: 99, Status: "enable", CronExpr: "@every 1h"}); err != nil {
		t.Fatalf("停止后 SyncTask 不应报错: %v", err)
	}
	if len(s.entries) != 0 {
		t.Fatal("停止后 SyncTask 不应注册新条目")
	}
}

// TestStopRespectsTimeoutBudget 校验存在忽略取消的卡死任务时，Stop 总耗时严格受 timeout 约束
func TestStopRespectsTimeoutBudget(t *testing.T) {
	s := newTestScheduler()
	release := make(chan struct{})
	defer close(release)

	if !s.beginExecution() {
		t.Fatal("应成功登记执行")
	}
	go func() {
		defer s.execWg.Done()
		<-release
	}()

	start := time.Now()
	s.Stop(150 * time.Millisecond)
	elapsed := time.Since(start)
	if elapsed > 400*time.Millisecond {
		t.Fatalf("Stop(150ms) 总耗时 %s 超出预算", elapsed)
	}
}

// TestEffectiveTimeout 校验单任务超时覆盖、全局默认值及上限保护（不依赖宿主机 .env.yaml）
func TestEffectiveTimeout(t *testing.T) {
	if got := computeEffectiveTimeout(7, 1800); got != 7*time.Second {
		t.Fatalf("任务覆盖超时 = %s, 期望 7s", got)
	}
	if got := computeEffectiveTimeout(0, 1800); got != 30*time.Minute {
		t.Fatalf("全局默认超时 = %s, 期望 30m", got)
	}
	if got := computeEffectiveTimeout(0, 0); got != 0 {
		t.Fatalf("均未配置超时 = %s, 期望 0", got)
	}
	if got := computeEffectiveTimeout(math.MaxInt32+100, 1800); got != time.Duration(math.MaxInt32)*time.Second {
		t.Fatalf("超上限超时 = %s, 期望夹紧至 MaxInt32 秒", got)
	}
}

// TestAdvisoryLockKey 校验常规 ID 零碰撞与超大 uint64 ID 安全映射为 int64
func TestAdvisoryLockKey(t *testing.T) {
	k1 := advisoryLockKey(1)
	k2 := advisoryLockKey(2)
	if k1 == k2 {
		t.Fatal("不同任务 ID 不应产生相同锁键")
	}

	large1 := advisoryLockKey(uint(math.MaxUint32) + 1)
	large2 := advisoryLockKey(uint(math.MaxUint32) + 2)
	if large1 == large2 || large1 == k1 {
		t.Fatalf("大 ID 锁键碰撞: large1=%d large2=%d k1=%d", large1, large2, k1)
	}
}

func TestTruncateLogMessageUTF8(t *testing.T) {
	got := truncateLogMessage("你好"+string(make([]byte, 9000)), 100)
	if !utf8.ValidString(got) {
		t.Fatal("截断后的日志消息不是合法 UTF-8")
	}
}
