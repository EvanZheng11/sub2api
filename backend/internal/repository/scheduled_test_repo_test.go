//go:build unit

package repository

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestScheduledClaimRunSQL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		locked  bool
		count   int64
		execErr error
	}{
		{"成功锁直到显式释放", true, 1, nil}, {"其他实例已锁定", false, 0, nil},
		{"已修改计划CAS失败", true, 0, nil}, {"数据库错误释放锁", true, 0, errors.New("mock failure")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now()
			p := &service.ScheduledTestPlan{ID: 12, UpdatedAt: now.Add(-time.Minute)}
			mock.ExpectQuery("SELECT pg_try_advisory_lock").WithArgs(p.ID).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(tc.locked))
			if tc.locked {
				e := mock.ExpectExec("UPDATE scheduled_test_plans").WithArgs(p.ID, now, now.Add(time.Minute), p.UpdatedAt)
				if tc.execErr != nil {
					e.WillReturnError(tc.execErr)
				} else {
					e.WillReturnResult(sqlmock.NewResult(0, tc.count))
				}
				mock.ExpectQuery("SELECT pg_advisory_unlock").WithArgs(p.ID).WillReturnRows(sqlmock.NewRows([]string{"unlocked"}).AddRow(true))
			}
			release, claimed, err := NewScheduledTestPlanRepository(db).ClaimRun(context.Background(), p, now, now.Add(time.Minute))
			require.Equal(t, tc.execErr != nil, err != nil)
			require.Equal(t, tc.locked && tc.count == 1, claimed)
			if claimed {
				require.NotNil(t, release)
				release()
				release()
			} else {
				require.Nil(t, release)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestScheduledManualClaimSQL(t *testing.T) {
	for _, tc := range []struct {
		name   string
		locked bool
		count  int64
		err    error
	}{
		{"暂停计划也允许执行", true, 1, nil},
		{"同计划已锁", false, 0, nil},
		{"配置CAS失败", true, 0, nil},
		{"写入失败释放", true, 0, errors.New("write failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			now := time.Now()
			p := &service.ScheduledTestPlan{ID: 12, UpdatedAt: now.Add(-time.Hour)}
			key := `hashtextextended('scheduled_test_plan:' || $1::text, 0)`
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT pg_try_advisory_lock(` + key + `)`)).WithArgs(p.ID).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(tc.locked))
			if tc.locked {
				// 精确验证没有 enabled/next_run_at/updated_at 的写入。
				exec := mock.ExpectExec(regexp.QuoteMeta(`UPDATE scheduled_test_plans SET last_run_at=$2 WHERE id=$1 AND updated_at=$3`)).WithArgs(p.ID, now, p.UpdatedAt)
				if tc.err != nil {
					exec.WillReturnError(tc.err)
				} else {
					exec.WillReturnResult(sqlmock.NewResult(0, tc.count))
				}
				mock.ExpectQuery(regexp.QuoteMeta(`SELECT pg_advisory_unlock(` + key + `)`)).WithArgs(p.ID).WillReturnRows(sqlmock.NewRows([]string{"unlocked"}).AddRow(true))
			}
			release, claimed, err := NewScheduledTestPlanRepository(db).ClaimManualRun(context.Background(), p, now)
			require.Equal(t, tc.err != nil, err != nil)
			require.Equal(t, tc.locked && tc.count == 1, claimed)
			if claimed {
				release()
				release()
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// 仅在显式指定独占临时数据库时执行，不读取项目配置或默认生产连接。
func TestScheduledRepositoryTemporaryPostgres(t *testing.T) {
	dsn := os.Getenv("SCHEDULED_TEST_TEMP_DSN")
	if dsn == "" {
		t.Skip("未指定独占临时 PostgreSQL")
	}
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", u.Hostname(), "只允许显式隔离的本地临时数据库")
	require.NotEqual(t, "5432", u.Port())
	require.Equal(t, "/timed_tests", u.Path)
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	require.NoError(t, db.PingContext(ctx))
	_, err = db.ExecContext(ctx, `CREATE TABLE accounts(id BIGSERIAL PRIMARY KEY,name TEXT NOT NULL,
 priority INTEGER NOT NULL DEFAULT 23, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), deleted_at TIMESTAMPTZ);
 CREATE TABLE scheduler_outbox(event_type TEXT NOT NULL, account_id BIGINT NOT NULL)`)
	require.NoError(t, err)
	for _, name := range []string{"246_test_questions.sql", "066_add_scheduled_test_tables.sql", "070_add_scheduled_test_auto_recover.sql"} {
		content, err := os.ReadFile(filepath.Join("../../migrations", name))
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(content))
		require.NoError(t, err)
	}
	// 在迁移前插入旧计划与结果，验证兼容默认值。
	_, err = db.ExecContext(ctx, `INSERT INTO accounts(name) VALUES ('测试账号');
 INSERT INTO scheduled_test_plans(account_id,model_id) VALUES (1,'legacy');
 INSERT INTO scheduled_test_results(plan_id,response_text) VALUES (1,'旧正文')`)
	require.NoError(t, err)
	content, err := os.ReadFile("../../migrations/251_scheduled_test_questions.sql")
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, string(content))
		require.NoError(t, err)
	}
	content, err = os.ReadFile("../../migrations/252_scheduled_test_account_degradation.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(content))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE scheduled_test_plans SET degradation_enabled=TRUE, degradation_match_text='旧匹配正文' WHERE id=1`)
	require.NoError(t, err)
	content, err = os.ReadFile("../../migrations/253_scheduled_test_degradation_on_mismatch.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(content))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO scheduled_test_plans(account_id,model_id,degradation_enabled,degradation_match_text,degradation_on_mismatch)
 VALUES (1,'candy',TRUE,'21',TRUE)`)
	require.NoError(t, err)
	content, err = os.ReadFile("../../migrations/254_scheduled_test_degradation_match_mode.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(content))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE scheduled_test_plans SET degradation_match_mode='exact' WHERE id=1`)
	require.ErrorContains(t, err, "scheduled_test_plans_degradation_match_mode_check")
	_, err = db.ExecContext(ctx, `UPDATE scheduled_test_plans SET degradation_match_mode=NULL WHERE id=1`)
	require.ErrorContains(t, err, "not-null constraint")
	plans := NewScheduledTestPlanRepository(db)
	results := NewScheduledTestResultRepository(db)
	legacy, err := plans.GetByID(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, legacy.TestQuestionID)
	require.Empty(t, legacy.ReasoningEffort)
	require.True(t, legacy.DegradationEnabled)
	require.Equal(t, "旧匹配正文", legacy.DegradationMatchText)
	require.False(t, legacy.DegradationOnMismatch)
	require.Equal(t, "contains", legacy.DegradationMatchMode)
	candy, err := plans.GetByID(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, "contains", candy.DegradationMatchMode)
	require.True(t, candy.DegradationOnMismatch)
	require.Equal(t, "21", candy.DegradationMatchText)
	old, err := results.ListByPlanID(ctx, 1, 50)
	require.NoError(t, err)
	require.Equal(t, "旧正文", old[0].ResponseText)
	require.Empty(t, old[0].Media)
	id := int64(1)
	due := time.Now().Add(-time.Minute)
	p, err := plans.Create(ctx, &service.ScheduledTestPlan{AccountID: 1, ModelID: "gpt-5.4", TestQuestionID: &id, ReasoningEffort: "high", CronExpression: "* * * * *", Enabled: true, MaxResults: 50, NextRunAt: &due, DegradationEnabled: true, DegradationMatchText: " 正文\n", DegradationOnMismatch: true, DegradationMatchMode: "regex"})
	require.NoError(t, err)
	require.Equal(t, "测试账号", p.AccountName)
	require.NotEmpty(t, p.QuestionTitle)
	require.True(t, p.DegradationEnabled)
	require.True(t, p.DegradationOnMismatch)
	require.Equal(t, "regex", p.DegradationMatchMode)
	require.Equal(t, " 正文\n", p.DegradationMatchText)
	// 重放迁移不覆盖已保存的正则模式。
	_, err = db.ExecContext(ctx, string(content))
	require.NoError(t, err)
	duePlans, err := plans.ListDue(ctx, time.Now())
	require.NoError(t, err)
	require.Len(t, duePlans, 1)
	require.True(t, duePlans[0].DegradationOnMismatch)
	require.Equal(t, "regex", duePlans[0].DegradationMatchMode)
	list, err := plans.List(ctx, &id)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.True(t, list[0].DegradationOnMismatch)
	require.Equal(t, "regex", list[0].DegradationMatchMode)
	byAccount, err := plans.ListByAccountID(ctx, 1)
	require.NoError(t, err)
	require.Len(t, byAccount, 3)
	now := time.Now()
	release, claimed, err := plans.ClaimRun(ctx, p, now, now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, claimed)
	// 即使另一次 tick 已经到期，长测试仍锁住：第二连接不能重入。
	_, claimed, err = plans.ClaimRun(ctx, p, now.Add(2*time.Minute), now.Add(3*time.Minute))
	require.NoError(t, err)
	require.False(t, claimed)
	_, manualClaimed, err := plans.ClaimManualRun(ctx, p, now)
	require.NoError(t, err)
	require.False(t, manualClaimed, "cron 持锁时 manual 不能执行")
	release()
	// 旧扫描的快照即便已释放也不能重复抢占。
	_, claimed, err = plans.ClaimRun(ctx, p, now.Add(2*time.Minute), now.Add(3*time.Minute))
	require.NoError(t, err)
	require.False(t, claimed)
	p, err = plans.GetByID(ctx, p.ID)
	require.NoError(t, err)
	require.True(t, p.NextRunAt.After(now))
	require.NotNil(t, p.LastRunAt)
	before := *p
	release, claimed, err = plans.ClaimManualRun(ctx, p, now.Add(time.Second))
	require.NoError(t, err)
	require.True(t, claimed)
	_, claimed, err = plans.ClaimRun(ctx, p, now.Add(2*time.Minute), now.Add(3*time.Minute))
	require.NoError(t, err)
	require.False(t, claimed, "manual 持锁时 cron 不能执行")
	_, claimed, err = plans.ClaimManualRun(ctx, p, now)
	require.NoError(t, err)
	require.False(t, claimed)
	release()
	p, err = plans.GetByID(ctx, p.ID)
	require.NoError(t, err)
	require.Equal(t, before.NextRunAt, p.NextRunAt)
	require.Equal(t, before.Enabled, p.Enabled)
	require.Equal(t, before.UpdatedAt, p.UpdatedAt)
	release, claimed, err = plans.ClaimRun(ctx, p, now.Add(2*time.Minute), now.Add(3*time.Minute))
	require.NoError(t, err)
	require.True(t, claimed, "释放后新快照在下个周期可以执行")
	release()
	saved, err := results.Create(ctx, &service.ScheduledTestResult{PlanID: p.ID, ModelID: p.ModelID, ReasoningEffort: p.ReasoningEffort, TestQuestionID: &id, QuestionTitle: "执行题名", QuestionPrompt: "执行提示词", QuestionType: "file", AccountName: p.AccountName, Status: "success", ResponseText: "新正文", StartedAt: now, FinishedAt: now, Media: []service.ScheduledTestMedia{{Type: "image", URL: "data:image/png;base64,QUJD", MimeType: "image/png"}}})
	require.NoError(t, err)
	require.Len(t, saved.Media, 1)
	p.ModelID = "gpt-other"
	p.ReasoningEffort = "low"
	p.DegradationEnabled = false
	p.DegradationOnMismatch = false
	p.DegradationMatchText = "新匹配正文"
	p.DegradationMatchMode = "contains"
	p, err = plans.Update(ctx, p)
	require.NoError(t, err)
	require.False(t, p.DegradationEnabled)
	require.False(t, p.DegradationOnMismatch)
	require.Equal(t, "新匹配正文", p.DegradationMatchText)
	require.Equal(t, "contains", p.DegradationMatchMode)
	_, err = db.ExecContext(ctx, `DELETE FROM test_questions WHERE id=1`)
	require.NoError(t, err)
	history, err := results.ListByPlanID(ctx, p.ID, 50)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, "gpt-5.4", history[0].ModelID)
	require.Equal(t, "high", history[0].ReasoningEffort)
	require.Equal(t, "执行提示词", history[0].QuestionPrompt)
	require.Len(t, history[0].Media, 1)
	list, err = plans.List(ctx, &id)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Empty(t, list[0].QuestionTitle)
	require.NoError(t, results.PruneOldResults(ctx, p.ID, 0))
	history, err = results.ListByPlanID(ctx, p.ID, 50)
	require.NoError(t, err)
	require.Empty(t, history)
	require.NoError(t, plans.Delete(ctx, p.ID))
	paused, err := plans.Create(ctx, &service.ScheduledTestPlan{AccountID: 1, ModelID: "legacy", CronExpression: "*/5 * * * *", Enabled: false, MaxResults: 50, NextRunAt: &due, DegradationMatchMode: "contains"})
	require.NoError(t, err)
	pausedBefore := *paused
	claimCtx, cancel := context.WithCancel(ctx)
	release, claimed, err = plans.ClaimManualRun(claimCtx, paused, now)
	require.NoError(t, err)
	require.True(t, claimed)
	cancel()
	release() // 取消后的释放使用独立 context。
	after, err := plans.GetByID(ctx, paused.ID)
	require.NoError(t, err)
	require.False(t, after.Enabled)
	require.Equal(t, pausedBefore.NextRunAt, after.NextRunAt)
	require.Equal(t, pausedBefore.CronExpression, after.CronExpression)
	release, claimed, err = plans.ClaimManualRun(ctx, after, now)
	require.NoError(t, err)
	require.True(t, claimed)
	release()
	stale := *after
	after.ModelID = "changed-model"
	_, err = plans.Update(ctx, after)
	require.NoError(t, err)
	_, claimed, err = plans.ClaimManualRun(ctx, &stale, now)
	require.NoError(t, err)
	require.False(t, claimed, "配置更新后旧快照不能执行")

	accounts := &accountRepository{sql: db}
	changed, err := accounts.DegradeAccountOnce(ctx, 1)
	require.NoError(t, err)
	require.True(t, changed)
	changed, err = accounts.DegradeAccountOnce(ctx, 1)
	require.NoError(t, err)
	require.False(t, changed)
	var priority, outboxEvents int
	var degraded bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT priority, degraded FROM accounts WHERE id=1`).Scan(&priority, &degraded))
	require.Equal(t, 33, priority)
	require.True(t, degraded)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduler_outbox WHERE account_id=1`).Scan(&outboxEvents))
	require.Equal(t, 1, outboxEvents)
}
