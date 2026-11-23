package service

import (
	"context"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/robfig/cron/v3"
)

const scheduledTestDefaultMaxWorkers = 10

// ScheduledTestRunnerService periodically scans due test plans and executes them.
type ScheduledTestRunnerService struct {
	planRepo       ScheduledTestPlanRepository
	scheduledSvc   *ScheduledTestService
	accountTestSvc *AccountTestService
	rateLimitSvc   *RateLimitService
	cfg            *config.Config

	cron      *cron.Cron
	startOnce sync.Once
	stopOnce  sync.Once
	runMu     sync.Mutex

	// cron 与手动任务共用额度，避免两套 worker 同时占满锁连接。
	slots      chan struct{}
	jobsMu     sync.Mutex
	jobs       map[string]*scheduledTestJob
	activeCron map[int64]bool
}

// NewScheduledTestRunnerService creates a new runner.
func NewScheduledTestRunnerService(
	planRepo ScheduledTestPlanRepository,
	scheduledSvc *ScheduledTestService,
	accountTestSvc *AccountTestService,
	rateLimitSvc *RateLimitService,
	cfg *config.Config,
) *ScheduledTestRunnerService {
	workers := scheduledTestDefaultMaxWorkers
	// 每条锁连接至少配一条执行/记账连接，所有入口共享此上限。
	if cfg != nil && cfg.Database.MaxOpenConns > 0 && cfg.Database.MaxOpenConns < workers*2 {
		workers = cfg.Database.MaxOpenConns / 2
	}
	return &ScheduledTestRunnerService{
		planRepo:       planRepo,
		scheduledSvc:   scheduledSvc,
		accountTestSvc: accountTestSvc,
		rateLimitSvc:   rateLimitSvc,
		cfg:            cfg,
		slots:          make(chan struct{}, workers),
		jobs:           make(map[string]*scheduledTestJob),
		activeCron:     make(map[int64]bool),
	}
}

// Start begins the cron ticker (every minute).
func (s *ScheduledTestRunnerService) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		loc := time.Local
		if s.cfg != nil {
			if parsed, err := time.LoadLocation(s.cfg.Timezone); err == nil && parsed != nil {
				loc = parsed
			}
		}

		c := cron.New(cron.WithParser(scheduledTestCronParser), cron.WithLocation(loc))
		_, err := c.AddFunc("* * * * *", func() { s.runScheduled() })
		if err != nil {
			logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] not started (invalid schedule): %v", err)
			return
		}
		s.cron = c
		s.cron.Start()
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] started (tick=every minute)")
	})
}

// Stop gracefully shuts down the cron scheduler.
func (s *ScheduledTestRunnerService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		if s.cron != nil {
			ctx := s.cron.Stop()
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
				logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] cron stop timed out")
			}
		}
	})
}

func (s *ScheduledTestRunnerService) runScheduled() {
	// 一个实例最多一轮扫描，避免长测试积累多轮等待与数据库锁连接。
	if !s.runMu.TryLock() {
		return
	}
	defer s.runMu.Unlock()
	// Delay 10s so execution lands at ~:10 of each minute instead of :00.
	time.Sleep(10 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	now := time.Now()
	plans, err := s.planRepo.ListDue(ctx, now)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] ListDue error: %v", err)
		return
	}
	if len(plans) == 0 {
		return
	}

	logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] found %d due plans", len(plans))

	if cap(s.slots) < 1 {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] database pool requires at least 2 connections")
		return
	}
	var wg sync.WaitGroup

	for _, plan := range plans {
		select {
		case s.slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(p *ScheduledTestPlan) {
			defer wg.Done()
			defer func() { <-s.slots }()
			s.runClaimedCronPlan(ctx, p)
		}(plan)
	}

	wg.Wait()
}

func (s *ScheduledTestRunnerService) runOnePlan(ctx context.Context, plan *ScheduledTestPlan) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return
	}
	s.runClaimedCronPlan(ctx, plan)
}

func (s *ScheduledTestRunnerService) runClaimedCronPlan(ctx context.Context, plan *ScheduledTestPlan) {
	s.jobsMu.Lock()
	if s.activeCron[plan.ID] {
		s.jobsMu.Unlock()
		return
	}
	s.activeCron[plan.ID] = true
	s.jobsMu.Unlock()
	defer func() {
		s.jobsMu.Lock()
		delete(s.activeCron, plan.ID)
		s.jobsMu.Unlock()
	}()
	// 先推进时间再执行，失败也不会在下一 tick 无界重跑；会话锁覆盖整个长测试。
	now := time.Now()
	nextRun, err := computeNextRun(plan.CronExpression, now)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d invalid cron: %v", plan.ID, err)
		return
	}
	release, claimed, err := s.planRepo.ClaimRun(ctx, plan, now, nextRun)
	if err != nil || !claimed {
		if err != nil {
			logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d claim failed: %v", plan.ID, err)
		}
		return
	}
	defer release()
	_, _ = s.executePlan(ctx, plan, true)
}

// 两种入口共用执行、独立保存 context 与 autoRecover；上游测试失败由 result 表达。
func (s *ScheduledTestRunnerService) executePlan(ctx context.Context, plan *ScheduledTestPlan, automatic bool) (*ScheduledTestResult, error) {
	result, err := s.accountTestSvc.runScheduledTest(ctx, plan, automatic)
	if err != nil || result == nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d stage=execute failed error_type=%T", plan.ID, err)
		return nil, errScheduledTestExecute
	}
	// 上游超时/取消后仍需保存错误结果，不复用已取消的扫描 context。
	persistCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	degrade := false
	if automatic && plan.DegradationEnabled && !result.accountAlreadyDegraded && plan.DegradationMatchText != "" &&
		result.Status == TestRecordStatusSuccess {
		if plan.DegradationOnMismatch {
			degrade = result.answerMismatch
		} else {
			degrade = result.ResponseText == plan.DegradationMatchText
		}
	}
	if err := s.scheduledSvc.SaveResult(persistCtx, plan.ID, plan.MaxResults, result); err != nil {
		// 不记录原始存储错误，驱动错误可能包含完整 SQL 参数或结果正文。
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d stage=save failed error_type=%T", plan.ID, err)
		return nil, errScheduledTestSave
	}

	if degrade {
		s.tryDegradeAccount(persistCtx, plan)
	}
	// Auto-recover account if test succeeded and auto_recover is enabled.
	if result.Status == "success" && plan.AutoRecover {
		s.tryRecoverAccount(persistCtx, plan.AccountID, plan.ID)
	}
	return result, nil
}

func (s *ScheduledTestRunnerService) tryDegradeAccount(ctx context.Context, plan *ScheduledTestPlan) {
	repo, ok := s.accountTestSvc.accountRepo.(AccountDegradationRepository)
	if !ok {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d account=%d 降级存储不可用", plan.ID, plan.AccountID)
		return
	}
	changed, err := repo.DegradeAccountOnce(ctx, plan.AccountID)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d account=%d 降级失败 error_type=%T", plan.ID, plan.AccountID, err)
	} else if changed {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d account=%d 已降级", plan.ID, plan.AccountID)
	}
}

// tryRecoverAccount attempts to recover an account from recoverable runtime state.
func (s *ScheduledTestRunnerService) tryRecoverAccount(ctx context.Context, accountID int64, planID int64) {
	if s.rateLimitSvc == nil {
		return
	}

	recovery, err := s.rateLimitSvc.RecoverAccountAfterSuccessfulTest(ctx, accountID)
	if err != nil {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d auto-recover failed: %v", planID, err)
		return
	}
	if recovery == nil {
		return
	}

	if recovery.ClearedError {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d auto-recover: account=%d recovered from error status", planID, accountID)
	}
	if recovery.ClearedRateLimit {
		logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d auto-recover: account=%d cleared rate-limit/runtime state", planID, accountID)
	}
}
