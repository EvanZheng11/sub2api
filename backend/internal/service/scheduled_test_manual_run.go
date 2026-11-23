package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

var (
	ErrScheduledTestPlanNotFound = errors.New("计划不存在")
	ErrScheduledTestRunNotFound  = errors.New("运行记录不存在或已过期")
	ErrScheduledTestRunConflict  = errors.New("计划正在执行或配置已变更，请稍后重试")
	ErrScheduledTestRunBusy      = errors.New("测试执行容量已满，请稍后重试")
	errScheduledTestExecute      = errors.New("无法执行测试")
	errScheduledTestSave         = errors.New("无法保存测试结果")
)

const (
	scheduledTestJobTTL = 15 * time.Minute
	// 结果可包含内联媒体，完成任务仅保留少量；历史结果仍在数据库中。
	scheduledTestCompletedJobs = 8
)

// ScheduledTestRun 是进程内异步任务状态；completed 包括已保存的测试失败结果。
type ScheduledTestRun struct {
	RunID  string               `json:"run_id"`
	Status string               `json:"status"`
	Result *ScheduledTestResult `json:"result,omitempty"`
	Error  string               `json:"error,omitempty"`
}

type scheduledTestJob struct {
	ScheduledTestRun
	planID     int64
	finishedAt time.Time
}

// RunNow 返回前完成跨实例 claim，后台执行不继承 HTTP 的取消或超时。
func (s *ScheduledTestRunnerService) RunNow(ctx context.Context, planID int64) (*ScheduledTestRun, error) {
	claimCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	plan, err := s.planRepo.GetByID(claimCtx, planID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && plan == nil) {
		return nil, ErrScheduledTestPlanNotFound
	}
	if err != nil {
		return nil, errScheduledTestExecute
	}

	runID := rand.Text()
	s.jobsMu.Lock()
	s.pruneJobsLocked(time.Now())
	if s.activeCron[planID] {
		s.jobsMu.Unlock()
		return nil, ErrScheduledTestRunConflict
	}
	for _, job := range s.jobs {
		if job.planID == planID && job.Status == "running" {
			s.jobsMu.Unlock()
			return nil, ErrScheduledTestRunConflict
		}
	}
	select {
	case s.slots <- struct{}{}:
	default:
		s.jobsMu.Unlock()
		return nil, ErrScheduledTestRunBusy
	}
	// claim 期间也预留 running，防止同进程重复请求争抢额度。
	s.jobs[runID] = &scheduledTestJob{ScheduledTestRun: ScheduledTestRun{RunID: runID, Status: "running"}, planID: planID}
	s.jobsMu.Unlock()
	started := false
	defer func() {
		if !started {
			s.jobsMu.Lock()
			delete(s.jobs, runID)
			s.jobsMu.Unlock()
			<-s.slots
		}
	}()

	release, claimed, err := s.planRepo.ClaimManualRun(claimCtx, plan, time.Now())
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d run=%s stage=claim failed", planID, runID)
		return nil, errScheduledTestExecute
	}
	if !claimed {
		// 删除与配置更新均可能使 CAS 失败；仅真正删除返回 404。
		if _, err := s.planRepo.GetByID(claimCtx, planID); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrScheduledTestPlanNotFound
		}
		return nil, ErrScheduledTestRunConflict
	}
	if err := claimCtx.Err(); err != nil {
		release()
		return nil, errScheduledTestExecute
	}
	started = true
	logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d run=%s manual started", planID, runID)
	go s.runManualPlan(runID, plan, release)
	return &ScheduledTestRun{RunID: runID, Status: "running"}, nil
}

func (s *ScheduledTestRunnerService) runManualPlan(runID string, plan *ScheduledTestPlan, release func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	defer func() { <-s.slots }()
	var result *ScheduledTestResult
	var runErr error
	defer func() {
		if recover() != nil {
			// 不输出 panic 值，避免上游或驱动将凭据写入日志/状态缓存。
			runErr = errScheduledTestExecute
		}
		s.jobsMu.Lock()
		job := s.jobs[runID]
		job.finishedAt = time.Now()
		if runErr != nil {
			job.Status, job.Error = "failed", runErr.Error()
		} else {
			job.Status, job.Result = "completed", result
		}
		s.pruneJobsLocked(job.finishedAt)
		s.jobsMu.Unlock()
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d run=%s finished system_failed=%t", plan.ID, runID, runErr != nil)
	}()
	// 先释放 PG 锁，再发布终态，查询到 completed 后可安全重新发起。
	defer release()
	result, runErr = s.executePlan(ctx, plan, false)
}

func (s *ScheduledTestRunnerService) GetRun(planID int64, runID string) (*ScheduledTestRun, error) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	s.pruneJobsLocked(time.Now())
	job := s.jobs[runID]
	if job == nil || job.planID != planID {
		return nil, ErrScheduledTestRunNotFound
	}
	run := job.ScheduledTestRun
	return &run, nil
}

// 仅淘汰终态，running（含 claim 阶段）永远不能被容量/TTL 清理。
func (s *ScheduledTestRunnerService) pruneJobsLocked(now time.Time) {
	completed := 0
	for id, job := range s.jobs {
		if job.Status == "running" {
			continue
		}
		if now.Sub(job.finishedAt) >= scheduledTestJobTTL {
			delete(s.jobs, id)
		} else {
			completed++
		}
	}
	for completed > scheduledTestCompletedJobs {
		oldestID := ""
		var oldest time.Time
		for id, job := range s.jobs {
			if job.Status != "running" && (oldestID == "" || job.finishedAt.Before(oldest)) {
				oldestID, oldest = id, job.finishedAt
			}
		}
		delete(s.jobs, oldestID)
		completed--
	}
}
