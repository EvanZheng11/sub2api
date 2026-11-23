package service

import (
	"context"
	"time"
)

// ScheduledTestPlan represents a scheduled test plan domain model.
type ScheduledTestPlan struct {
	TestQuestionID        *int64     `json:"test_question_id,omitempty"`
	ReasoningEffort       string     `json:"reasoning_effort"`
	AccountName           string     `json:"account_name"`
	QuestionTitle         string     `json:"question_title"`
	ID                    int64      `json:"id"`
	AccountID             int64      `json:"account_id"`
	ModelID               string     `json:"model_id"`
	CronExpression        string     `json:"cron_expression"`
	Enabled               bool       `json:"enabled"`
	MaxResults            int        `json:"max_results"`
	AutoRecover           bool       `json:"auto_recover"`
	DegradationEnabled    bool       `json:"degradation_enabled"`
	DegradationMatchText  string     `json:"degradation_match_text"`
	DegradationOnMismatch bool       `json:"degradation_on_mismatch"`
	LastRunAt             *time.Time `json:"last_run_at"`
	NextRunAt             *time.Time `json:"next_run_at"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// ScheduledTestResult represents a single test execution result.
type ScheduledTestResult struct {
	accountAlreadyDegraded bool // 本轮开始时的状态，仅供调度器使用。
	answerMismatch         bool
	ModelID                string               `json:"model_id"`
	ReasoningEffort        string               `json:"reasoning_effort"`
	TestQuestionID         *int64               `json:"test_question_id,omitempty"`
	QuestionTitle          string               `json:"question_title"`
	QuestionPrompt         string               `json:"question_prompt"`
	QuestionType           string               `json:"question_type"`
	AccountName            string               `json:"account_name"`
	Media                  []ScheduledTestMedia `json:"media"`
	ID                     int64                `json:"id"`
	PlanID                 int64                `json:"plan_id"`
	Status                 string               `json:"status"`
	ResponseText           string               `json:"response_text"`
	ErrorMessage           string               `json:"error_message"`
	LatencyMs              int64                `json:"latency_ms"`
	StartedAt              time.Time            `json:"started_at"`
	FinishedAt             time.Time            `json:"finished_at"`
	CreatedAt              time.Time            `json:"created_at"`
}

// ScheduledTestMedia 只保存受限的内联媒体，不依赖题库历史文件。
type ScheduledTestMedia struct {
	Type     string `json:"type"`
	URL      string `json:"url"`
	MimeType string `json:"mime_type,omitempty"`
}

// ScheduledTestPlanRepository defines the data access interface for test plans.
type ScheduledTestPlanRepository interface {
	Create(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	GetByID(ctx context.Context, id int64) (*ScheduledTestPlan, error)
	ListByAccountID(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error)
	ListDue(ctx context.Context, now time.Time) ([]*ScheduledTestPlan, error)
	List(ctx context.Context, questionID *int64) ([]*ScheduledTestPlan, error)
	// ClaimRun 跨实例独占计划，并在调用上游前推进 next_run_at；release 必须调用。
	ClaimRun(ctx context.Context, plan *ScheduledTestPlan, now, next time.Time) (release func(), claimed bool, err error)
	// ClaimManualRun 使用同一锁，允许暂停计划；只对配置版本做 CAS，不改变原定频率。
	ClaimManualRun(ctx context.Context, plan *ScheduledTestPlan, now time.Time) (release func(), claimed bool, err error)
	Update(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error)
	Delete(ctx context.Context, id int64) error
	UpdateAfterRun(ctx context.Context, id int64, lastRunAt time.Time, nextRunAt time.Time) error
}

// ScheduledTestResultRepository defines the data access interface for test results.
type ScheduledTestResultRepository interface {
	Create(ctx context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error)
	ListByPlanID(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error)
	PruneOldResults(ctx context.Context, planID int64, keepCount int) error
}
