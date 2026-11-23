package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/robfig/cron/v3"
)

var scheduledTestCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ScheduledTestService provides CRUD operations for scheduled test plans and results.
type ScheduledTestService struct {
	planRepo       ScheduledTestPlanRepository
	resultRepo     ScheduledTestResultRepository
	accountTestSvc *AccountTestService
}

// NewScheduledTestService creates a new ScheduledTestService.
func NewScheduledTestService(
	planRepo ScheduledTestPlanRepository,
	resultRepo ScheduledTestResultRepository,
	accountTestSvc *AccountTestService,
) *ScheduledTestService {
	return &ScheduledTestService{
		planRepo:       planRepo,
		resultRepo:     resultRepo,
		accountTestSvc: accountTestSvc,
	}
}

// CreatePlan validates the cron expression, computes next_run_at, and persists the plan.
func (s *ScheduledTestService) CreatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := s.validatePlan(ctx, plan); err != nil {
		return nil, err
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun

	if plan.MaxResults <= 0 {
		plan.MaxResults = 50
	}

	return s.planRepo.Create(ctx, plan)
}

// GetPlan retrieves a plan by ID.
func (s *ScheduledTestService) GetPlan(ctx context.Context, id int64) (*ScheduledTestPlan, error) {
	return s.planRepo.GetByID(ctx, id)
}

// ListPlansByAccount returns all plans for a given account.
func (s *ScheduledTestService) ListPlansByAccount(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error) {
	return s.planRepo.ListByAccountID(ctx, accountID)
}

// UpdatePlan validates cron and updates the plan.
func (s *ScheduledTestService) UpdatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	if err := s.validatePlan(ctx, plan); err != nil {
		return nil, err
	}
	nextRun, err := computeNextRun(plan.CronExpression, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	plan.NextRunAt = &nextRun

	return s.planRepo.Update(ctx, plan)
}

// DeletePlan removes a plan and its results (via CASCADE).
func (s *ScheduledTestService) DeletePlan(ctx context.Context, id int64) error {
	return s.planRepo.Delete(ctx, id)
}

// ListResults returns the most recent results for a plan.
func (s *ScheduledTestService) ListResults(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.resultRepo.ListByPlanID(ctx, planID, limit)
}

// SaveResult inserts a result and prunes old entries beyond maxResults.
func (s *ScheduledTestService) SaveResult(ctx context.Context, planID int64, maxResults int, result *ScheduledTestResult) error {
	result.PlanID = planID
	saved, err := s.resultRepo.Create(ctx, result)
	if err != nil {
		return err
	}
	// 将数据库生成的 ID/时间等返回给异步查询，与结果列表保持一致。
	*result = *saved
	return s.resultRepo.PruneOldResults(ctx, planID, maxResults)
}

func computeNextRun(cronExpr string, from time.Time) (time.Time, error) {
	sched, err := scheduledTestCronParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	next := sched.Next(from)
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("cron 没有可执行的时间")
	}
	return next, nil
}

func (s *ScheduledTestService) ListPlans(ctx context.Context, questionID *int64) ([]*ScheduledTestPlan, error) {
	return s.planRepo.List(ctx, questionID)
}

func (s *ScheduledTestService) validatePlan(ctx context.Context, plan *ScheduledTestPlan) error {
	if plan.AccountID <= 0 || plan.MaxResults < 0 || plan.MaxResults > 1000 {
		return fmt.Errorf("账号或结果保留数量无效（最多 1000 条）")
	}
	if plan.DegradationEnabled && plan.DegradationMatchText == "" {
		return fmt.Errorf("启用自动降级时必须填写匹配正文")
	}
	if len(plan.DegradationMatchText) > maxTestRecordResponseBytes || strings.ContainsRune(plan.DegradationMatchText, 0) {
		return fmt.Errorf("匹配正文不能超过 64 KiB 或包含空字符")
	}
	plan.ModelID = strings.TrimSpace(plan.ModelID)
	if len(plan.ModelID) > 100 || strings.ContainsFunc(plan.ModelID, unicode.IsControl) || strings.ContainsAny(plan.ModelID, " \t") {
		return fmt.Errorf("模型标识无效")
	}
	if plan.TestQuestionID != nil && (*plan.TestQuestionID <= 0 || plan.ModelID == "") {
		return fmt.Errorf("题库计划必须指定有效题目与模型")
	}
	if s.accountTestSvc == nil {
		return fmt.Errorf("账号测试服务不可用")
	}
	account, err := s.accountTestSvc.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil {
		return fmt.Errorf("账号不存在: %w", err)
	}
	if plan.ModelID != "" && !account.IsModelSupported(plan.ModelID) {
		return fmt.Errorf("账号不支持此模型")
	}
	mode := AccountTestModeDefault
	if plan.TestQuestionID != nil {
		question, err := s.accountTestSvc.scheduledQuestion(ctx, *plan.TestQuestionID)
		if err != nil {
			return err
		}
		if err := validateScheduledQuestionModel(account, plan.ModelID, question); err != nil {
			return err
		}
		mode = scheduledQuestionMode(question)
	}
	effort, err := resolveAccountTestReasoningEffort(account, plan.ModelID, mode, plan.ReasoningEffort)
	if err != nil {
		return err
	}
	plan.ReasoningEffort = effort
	return accountTestEffortProtocolError(account, plan.ModelID, mode)
}
