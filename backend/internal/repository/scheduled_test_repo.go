package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 计划名称由子查询读取，避免账号/题目删除后丢失计划，结果中的名称则是执行快照。
const planColumns = `id, account_id, model_id, cron_expression, enabled, max_results, auto_recover,
 last_run_at, next_run_at, created_at, updated_at, test_question_id, reasoning_effort, degradation_enabled, degradation_match_text, degradation_on_mismatch, degradation_match_mode,
 COALESCE((SELECT name FROM accounts WHERE accounts.id = scheduled_test_plans.account_id), ''),
 COALESCE((SELECT title FROM test_questions WHERE test_questions.id = scheduled_test_plans.test_question_id), '')`

type scheduledTestPlanRepository struct{ db *sql.DB }

func NewScheduledTestPlanRepository(db *sql.DB) service.ScheduledTestPlanRepository {
	return &scheduledTestPlanRepository{db: db}
}

func (r *scheduledTestPlanRepository) Create(ctx context.Context, p *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	return scanPlan(r.db.QueryRowContext(ctx, `INSERT INTO scheduled_test_plans
 (account_id, model_id, cron_expression, enabled, max_results, auto_recover, next_run_at, test_question_id, reasoning_effort,
 degradation_enabled, degradation_match_text, degradation_on_mismatch, degradation_match_mode)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING `+planColumns,
		p.AccountID, p.ModelID, p.CronExpression, p.Enabled, p.MaxResults, p.AutoRecover, p.NextRunAt, p.TestQuestionID, p.ReasoningEffort,
		p.DegradationEnabled, p.DegradationMatchText, p.DegradationOnMismatch, p.DegradationMatchMode))
}

func (r *scheduledTestPlanRepository) GetByID(ctx context.Context, id int64) (*service.ScheduledTestPlan, error) {
	return scanPlan(r.db.QueryRowContext(ctx, `SELECT `+planColumns+` FROM scheduled_test_plans WHERE id=$1`, id))
}

func (r *scheduledTestPlanRepository) queryPlans(ctx context.Context, where string, args ...any) ([]*service.ScheduledTestPlan, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+planColumns+` FROM scheduled_test_plans `+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanPlans(rows)
}

func (r *scheduledTestPlanRepository) ListByAccountID(ctx context.Context, id int64) ([]*service.ScheduledTestPlan, error) {
	return r.queryPlans(ctx, `WHERE account_id=$1 ORDER BY created_at DESC, id DESC`, id)
}

func (r *scheduledTestPlanRepository) List(ctx context.Context, questionID *int64) ([]*service.ScheduledTestPlan, error) {
	if questionID != nil {
		return r.queryPlans(ctx, `WHERE test_question_id=$1 ORDER BY created_at DESC, id DESC`, *questionID)
	}
	return r.queryPlans(ctx, `ORDER BY created_at DESC, id DESC`)
}

func (r *scheduledTestPlanRepository) ListDue(ctx context.Context, now time.Time) ([]*service.ScheduledTestPlan, error) {
	return r.queryPlans(ctx, `WHERE enabled=true AND next_run_at <= $1 ORDER BY next_run_at ASC`, now)
}

func (r *scheduledTestPlanRepository) Update(ctx context.Context, p *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	return scanPlan(r.db.QueryRowContext(ctx, `UPDATE scheduled_test_plans SET
 model_id=$2, cron_expression=$3, enabled=$4, max_results=$5, auto_recover=$6, next_run_at=$7,
 test_question_id=$8, reasoning_effort=$9, degradation_enabled=$10, degradation_match_text=$11, degradation_on_mismatch=$12, degradation_match_mode=$13,
 updated_at=NOW() WHERE id=$1 RETURNING `+planColumns,
		p.ID, p.ModelID, p.CronExpression, p.Enabled, p.MaxResults, p.AutoRecover, p.NextRunAt, p.TestQuestionID, p.ReasoningEffort,
		p.DegradationEnabled, p.DegradationMatchText, p.DegradationOnMismatch, p.DegradationMatchMode))
}

func (r *scheduledTestPlanRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_test_plans WHERE id=$1`, id)
	return err
}

func (r *scheduledTestPlanRepository) UpdateAfterRun(ctx context.Context, id int64, last, next time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE scheduled_test_plans SET last_run_at=$2, next_run_at=$3, updated_at=NOW() WHERE id=$1`, id, last, next)
	return err
}

// ClaimRun 在专用连接上持有会话锁，长测试跨 tick/实例也不会重复启动。
// 不持有长事务；进程退出时 PostgreSQL 自动释放锁。执行前 CAS 推进到期时间，失败不会热循环。
func (r *scheduledTestPlanRepository) ClaimRun(ctx context.Context, p *service.ScheduledTestPlan, now, next time.Time) (func(), bool, error) {
	return r.claimRun(ctx, p, now, &next)
}

func (r *scheduledTestPlanRepository) ClaimManualRun(ctx context.Context, p *service.ScheduledTestPlan, now time.Time) (func(), bool, error) {
	return r.claimRun(ctx, p, now, nil)
}

// 手动和定时执行必须在同一专用会话上使用同一 advisory key。
func (r *scheduledTestPlanRepository) claimRun(ctx context.Context, p *service.ScheduledTestPlan, now time.Time, next *time.Time) (func(), bool, error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	const lockKey = `hashtextextended('scheduled_test_plan:' || $1::text, 0)`
	var locked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(`+lockKey+`)`, p.ID).Scan(&locked); err != nil {
		// 请求取消时无法确认服务端是否已经获得锁，丢弃会话，不能带锁归还连接池。
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
		return nil, false, err
	}
	if !locked {
		_ = conn.Close()
		return nil, false, nil
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var unlocked bool
			err := conn.QueryRowContext(cleanup, `SELECT pg_advisory_unlock(`+lockKey+`)`, p.ID).Scan(&unlocked)
			if err != nil || !unlocked {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
			_ = conn.Close()
		})
	}
	var res sql.Result
	if next == nil {
		// 不写 updated_at：这是配置 CAS 版本，手动运行本身不使旧 cron 扫描失效。
		res, err = conn.ExecContext(ctx, `UPDATE scheduled_test_plans
 SET last_run_at=$2 WHERE id=$1 AND updated_at=$3`, p.ID, now, p.UpdatedAt)
	} else {
		res, err = conn.ExecContext(ctx, `UPDATE scheduled_test_plans
 SET last_run_at=$2, next_run_at=$3, updated_at=NOW()
 WHERE id=$1 AND enabled=true AND next_run_at <= $2 AND updated_at=$4`, p.ID, now, *next, p.UpdatedAt)
	}
	if err != nil {
		release()
		return nil, false, err
	}
	count, err := res.RowsAffected()
	if err != nil || count != 1 {
		release()
		return nil, false, err
	}
	return release, true, nil
}

const resultColumns = `id, plan_id, status, response_text, error_message, latency_ms, started_at, finished_at, created_at,
 model_id, reasoning_effort, test_question_id, question_title, question_prompt, question_type, account_name, media`

type scheduledTestResultRepository struct{ db *sql.DB }

func NewScheduledTestResultRepository(db *sql.DB) service.ScheduledTestResultRepository {
	return &scheduledTestResultRepository{db: db}
}

func (r *scheduledTestResultRepository) Create(ctx context.Context, v *service.ScheduledTestResult) (*service.ScheduledTestResult, error) {
	if v.Media == nil {
		v.Media = []service.ScheduledTestMedia{}
	}
	media, err := json.Marshal(v.Media)
	if err != nil {
		return nil, err
	}
	return scanScheduledResult(r.db.QueryRowContext(ctx, `INSERT INTO scheduled_test_results
 (plan_id,status,response_text,error_message,latency_ms,started_at,finished_at,model_id,reasoning_effort,
 test_question_id,question_title,question_prompt,question_type,account_name,media)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING `+resultColumns,
		v.PlanID, v.Status, v.ResponseText, v.ErrorMessage, v.LatencyMs, v.StartedAt, v.FinishedAt, v.ModelID, v.ReasoningEffort,
		v.TestQuestionID, v.QuestionTitle, v.QuestionPrompt, v.QuestionType, v.AccountName, string(media)))
}

func (r *scheduledTestResultRepository) ListByPlanID(ctx context.Context, id int64, limit int) ([]*service.ScheduledTestResult, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+resultColumns+` FROM scheduled_test_results WHERE plan_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	results := []*service.ScheduledTestResult{}
	for rows.Next() {
		v, err := scanScheduledResult(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, v)
	}
	return results, rows.Err()
}

func (r *scheduledTestResultRepository) PruneOldResults(ctx context.Context, id int64, keep int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM scheduled_test_results WHERE id IN
 (SELECT id FROM scheduled_test_results WHERE plan_id=$1 ORDER BY created_at DESC,id DESC OFFSET $2)`, id, keep)
	return err
}

type scannable interface{ Scan(dest ...any) error }

func scanPlan(row scannable) (*service.ScheduledTestPlan, error) {
	p := &service.ScheduledTestPlan{}
	if err := row.Scan(&p.ID, &p.AccountID, &p.ModelID, &p.CronExpression, &p.Enabled, &p.MaxResults, &p.AutoRecover,
		&p.LastRunAt, &p.NextRunAt, &p.CreatedAt, &p.UpdatedAt, &p.TestQuestionID, &p.ReasoningEffort,
		&p.DegradationEnabled, &p.DegradationMatchText, &p.DegradationOnMismatch, &p.DegradationMatchMode, &p.AccountName, &p.QuestionTitle); err != nil {
		return nil, err
	}
	return p, nil
}
func scanPlans(rows *sql.Rows) ([]*service.ScheduledTestPlan, error) {
	plans := []*service.ScheduledTestPlan{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, rows.Err()
}
func scanScheduledResult(row scannable) (*service.ScheduledTestResult, error) {
	v := &service.ScheduledTestResult{}
	var media []byte
	if err := row.Scan(&v.ID, &v.PlanID, &v.Status, &v.ResponseText, &v.ErrorMessage, &v.LatencyMs, &v.StartedAt, &v.FinishedAt, &v.CreatedAt,
		&v.ModelID, &v.ReasoningEffort, &v.TestQuestionID, &v.QuestionTitle, &v.QuestionPrompt, &v.QuestionType, &v.AccountName, &media); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(media, &v.Media); err != nil {
		return nil, err
	}
	if v.Media == nil {
		v.Media = []service.ScheduledTestMedia{}
	}
	return v, nil
}
