//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 只替代用户存储与 SQL 数据库；路由注册、JWT 签发/验证、管理员角色校验及读服务均使用真实实现。
// 用户没有任何可用账号分组，仍能读取全部计划和结果；测试不连接真实上游或生产数据库。
type scheduledReadUsers struct {
	service.UserRepository
	user *service.User
}

func (r *scheduledReadUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	if id != r.user.ID {
		return nil, service.ErrUserNotFound
	}
	return r.user, nil
}
func (*scheduledReadUsers) GetUserAvatar(context.Context, int64) (*service.UserAvatar, error) {
	return nil, nil
}
func (*scheduledReadUsers) UpdateUserLastActiveAt(context.Context, int64, time.Time) error {
	return nil
}

func scheduledReadRouter(t *testing.T) (*gin.Engine, sqlmock.Sqlmock, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, mock.ExpectationsWereMet())
		_ = db.Close()
	})
	users := &scheduledReadUsers{user: &service.User{ID: 7, Role: service.RoleUser, Status: service.StatusActive, TokenVersion: 1, TokenVersionResolved: true}}
	cfg := &config.Config{}
	cfg.JWT.Secret = "scheduled-readonly-test-secret-32bytes"
	cfg.JWT.AccessTokenExpireMinutes = 60
	auth := service.NewAuthService(nil, users, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	userSvc := service.NewUserService(users, nil, nil, nil)
	token, err := auth.GenerateToken(context.Background(), users.user)
	require.NoError(t, err)
	scheduled := service.NewScheduledTestService(repository.NewScheduledTestPlanRepository(db), repository.NewScheduledTestResultRepository(db), nil)
	h := &handler.Handlers{Admin: &handler.AdminHandlers{ScheduledTest: adminhandler.NewScheduledTestHandler(scheduled, nil)}}
	r := gin.New()
	v1 := r.Group("/api/v1")
	// 审计旁路不替代鉴权；限流/后台模式使用正式中间件的未配置模式，不需要外部 Redis。
	audit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	RegisterUserRoutes(v1, h, middleware.NewJWTAuthMiddleware(auth, userSvc, nil, nil), audit, nil, nil)
	RegisterAdminRoutes(v1, h, middleware.NewAdminAuthMiddleware(auth, userSvc, nil, nil), audit, middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	return r, mock, token
}

func scheduledReadRequest(r *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func scheduledReadPlanRows() *sqlmock.Rows {
	now := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{"id", "account_id", "model_id", "cron_expression", "enabled", "max_results", "auto_recover", "last_run_at", "next_run_at", "created_at", "updated_at", "test_question_id", "reasoning_effort", "degradation_enabled", "degradation_match_text", "degradation_on_mismatch", "degradation_match_mode", "account_name", "question_title"}).
		AddRow(11, 101, "gpt-5", "* * * * *", true, 50, false, now, now.Add(time.Minute), now, now, 3, "high", true, "管理员配置的匹配正文", true, "regex", "其他组账号", "题目甲").
		AddRow(12, 202, "gpt-5", "0 * * * *", false, 50, false, nil, now.Add(time.Hour), now, now, 4, "low", false, "", false, "contains", "另一账号", "题目乙")
}

func scheduledReadResultRows() *sqlmock.Rows {
	now := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{"id", "plan_id", "status", "response_text", "error_message", "latency_ms", "started_at", "finished_at", "created_at", "model_id", "reasoning_effort", "test_question_id", "question_title", "question_prompt", "question_type", "account_name", "media"}).
		AddRow(31, 11, "failed", "已保存正文", "upstream [redacted]", 1000, now, now.Add(time.Second), now, "gpt-5", "high", 3, "执行时题目", "执行时提示词", "image", "执行时账号", `[{"type":"image","url":"data:image/png;base64,QUJD","mime_type":"image/png"}]`)
}

func TestScheduledTestReadonlyRoutesAuthenticatedData(t *testing.T) {
	r, mock, token := scheduledReadRouter(t)
	mock.ExpectQuery(`FROM scheduled_test_plans ORDER BY created_at DESC, id DESC`).WithArgs().WillReturnRows(scheduledReadPlanRows())
	w := scheduledReadRequest(r, "GET", "/scheduled-test-plans", token)
	require.Equal(t, 200, w.Code, w.Body.String())
	var plans []service.ScheduledTestPlan
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &plans))
	require.Len(t, plans, 2)
	require.Equal(t, int64(101), plans[0].AccountID)
	require.Equal(t, "其他组账号", plans[0].AccountName)
	require.Equal(t, "题目甲", plans[0].QuestionTitle)
	require.Equal(t, "high", plans[0].ReasoningEffort)
	require.NotNil(t, plans[0].NextRunAt)
	// 精确检查字段集合，防止将账号管理模型或其他敏感字段意外并入响应。
	var objects []map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &objects))
	require.Len(t, objects[0], 15)
	for _, field := range []string{"credentials", "proxy", "proxy_id", "api_key", "access_token", "extra", "degradation_enabled", "degradation_match_text", "degradation_match_mode", "degradation_on_mismatch"} {
		require.NotContains(t, objects[0], field)
		require.NotContains(t, objects[1], field)
	}

	mock.ExpectQuery(`FROM scheduled_test_plans WHERE test_question_id=\$1 ORDER BY created_at DESC, id DESC`).WithArgs(int64(99)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	w = scheduledReadRequest(r, "GET", "/scheduled-test-plans?test_question_id=99", token)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.JSONEq(t, `[]`, w.Body.String())

	mock.ExpectQuery(`FROM scheduled_test_results WHERE plan_id=\$1 ORDER BY created_at DESC,id DESC LIMIT \$2`).WithArgs(int64(11), 1).WillReturnRows(scheduledReadResultRows())
	w = scheduledReadRequest(r, "GET", "/scheduled-test-plans/11/results?limit=1", token)
	require.Equal(t, 200, w.Code, w.Body.String())
	var results []service.ScheduledTestResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &results))
	require.Len(t, results, 1)
	require.Equal(t, "执行时提示词", results[0].QuestionPrompt)
	require.Equal(t, "执行时账号", results[0].AccountName)
	require.Equal(t, "high", results[0].ReasoningEffort)
	require.Equal(t, "已保存正文", results[0].ResponseText)
	require.Equal(t, "upstream [redacted]", results[0].ErrorMessage)
	require.Equal(t, "failed", results[0].Status)
	require.Equal(t, int64(1000), results[0].LatencyMs)
	require.Equal(t, "data:image/png;base64,QUJD", results[0].Media[0].URL)
	objects = nil
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &objects))
	require.Len(t, objects[0], 17)
	for _, field := range []string{"credentials", "proxy", "proxy_id", "api_key", "access_token", "extra"} {
		require.NotContains(t, objects[0], field)
	}
}

func TestScheduledTestReadonlyRoutesPermissions(t *testing.T) {
	r, _, token := scheduledReadRouter(t)
	for _, path := range []string{"/scheduled-test-plans", "/scheduled-test-plans/11/results"} {
		for _, invalidToken := range []string{"", "invalid-jwt"} {
			w := scheduledReadRequest(r, "GET", path, invalidToken)
			require.Equal(t, 401, w.Code, path+": "+w.Body.String())
		}
	}
	// 真正经过 RegisterAdminRoutes + AdminAuthMiddleware，不用假中间件模拟 403。
	for _, tc := range []struct{ method, path string }{
		{"POST", "/admin/scheduled-test-plans"},
		{"PUT", "/admin/scheduled-test-plans/11"},
		{"DELETE", "/admin/scheduled-test-plans/11"},
		{"POST", "/admin/scheduled-test-plans/11/run"},
		{"GET", "/admin/scheduled-test-plans/11/runs/test-run"},
		{"GET", "/admin/accounts"},
		{"POST", "/admin/accounts/101/clear-degradation"},
	} {
		w := scheduledReadRequest(r, tc.method, tc.path, token)
		require.Equal(t, 403, w.Code, tc.method+" "+tc.path+": "+w.Body.String())
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, path := range []string{"/scheduled-test-plans", "/scheduled-test-plans/11", "/scheduled-test-plans/11/results", "/scheduled-test-plans/11/run", "/scheduled-test-plans/11/runs/test-run"} {
			w := scheduledReadRequest(r, method, path, token)
			require.Contains(t, []int{404, 405}, w.Code, method+" "+path+": "+w.Body.String())
		}
	}
	for _, path := range []string{"/scheduled-test-plans/11/run", "/scheduled-test-plans/11/runs/test-run"} {
		w := scheduledReadRequest(r, "GET", path, token)
		require.Equal(t, 404, w.Code, path)
	}
}

func TestScheduledTestReadonlyRoutesValidationAndLimit(t *testing.T) {
	r, mock, token := scheduledReadRouter(t)
	for _, path := range []string{
		"/scheduled-test-plans?test_question_id=bad", "/scheduled-test-plans?test_question_id=0", "/scheduled-test-plans?test_question_id=-1",
		"/scheduled-test-plans/bad/results", "/scheduled-test-plans/0/results", "/scheduled-test-plans/-1/results", "/scheduled-test-plans/9223372036854775808/results",
	} {
		w := scheduledReadRequest(r, "GET", path, token)
		require.Equal(t, 400, w.Code, path+": "+w.Body.String())
	}
	for _, tc := range []struct {
		query string
		limit int
	}{
		{"", 50}, {"?limit=2", 2}, {"?limit=100", 100}, {"?limit=101", 100}, {"?limit=999999", 100},
		{"?limit=bad", 50}, {"?limit=0", 50}, {"?limit=-1", 50}, {"?limit=9223372036854775808", 50},
	} {
		mock.ExpectQuery(`FROM scheduled_test_results WHERE plan_id=\$1 ORDER BY created_at DESC,id DESC LIMIT \$2`).WithArgs(int64(11), tc.limit).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		w := scheduledReadRequest(r, "GET", "/scheduled-test-plans/11/results"+tc.query, token)
		require.Equal(t, 200, w.Code, tc.query+": "+w.Body.String())
		require.JSONEq(t, `[]`, w.Body.String())
	}
}

func TestScheduledTestReadonlyRoutesHideStorageErrors(t *testing.T) {
	r, mock, token := scheduledReadRouter(t)
	for _, tc := range []struct{ path, sql string }{
		{"/scheduled-test-plans", "FROM scheduled_test_plans"},
		{"/scheduled-test-plans/11/results", "FROM scheduled_test_results"},
	} {
		mock.ExpectQuery(tc.sql).WillReturnError(errors.New("storage failure password=do-not-expose"))
		w := scheduledReadRequest(r, "GET", tc.path, token)
		require.Equal(t, 500, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "do-not-expose")
		require.NotContains(t, w.Body.String(), "storage failure")
	}
}
