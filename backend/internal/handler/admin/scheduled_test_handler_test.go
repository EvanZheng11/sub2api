//go:build unit

package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type scheduledHandlerPlans struct {
	service.ScheduledTestPlanRepository
	plan   *service.ScheduledTestPlan
	filter *int64
}

func (r *scheduledHandlerPlans) Create(_ context.Context, p *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	p.ID = 1
	p.AccountName = "账号"
	p.QuestionTitle = "题目"
	r.plan = p
	return p, nil
}
func (r *scheduledHandlerPlans) Update(_ context.Context, p *service.ScheduledTestPlan) (*service.ScheduledTestPlan, error) {
	r.plan = p
	return p, nil
}
func (r *scheduledHandlerPlans) GetByID(context.Context, int64) (*service.ScheduledTestPlan, error) {
	p := *r.plan
	return &p, nil
}
func (r *scheduledHandlerPlans) List(_ context.Context, id *int64) ([]*service.ScheduledTestPlan, error) {
	r.filter = id
	return []*service.ScheduledTestPlan{r.plan}, nil
}
func (r *scheduledHandlerPlans) ListByAccountID(context.Context, int64) ([]*service.ScheduledTestPlan, error) {
	return []*service.ScheduledTestPlan{r.plan}, nil
}
func (r *scheduledHandlerPlans) Delete(context.Context, int64) error { r.plan = nil; return nil }
func (r *scheduledHandlerPlans) ClaimManualRun(context.Context, *service.ScheduledTestPlan, time.Time) (func(), bool, error) {
	return func() {}, true, nil
}

type scheduledHandlerAccounts struct{ service.AccountRepository }

func (*scheduledHandlerAccounts) GetByID(context.Context, int64) (*service.Account, error) {
	return &service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey}, nil
}

type scheduledHandlerQuestions struct{}

func (*scheduledHandlerQuestions) GetByID(context.Context, int64) (*service.TestQuestion, error) {
	return &service.TestQuestion{ID: 2, Type: "file", Prompt: "真实题目"}, nil
}

type scheduledHandlerResults struct {
	service.ScheduledTestResultRepository
}

func (*scheduledHandlerResults) ListByPlanID(context.Context, int64, int) ([]*service.ScheduledTestResult, error) {
	id := int64(2)
	return []*service.ScheduledTestResult{{ModelID: "gpt-5.4", ReasoningEffort: "high", TestQuestionID: &id, Media: []service.ScheduledTestMedia{{Type: "image", URL: "data:image/png;base64,QUJD"}}}}, nil
}

func TestScheduledHandlerContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	plans := &scheduledHandlerPlans{}
	accountTest := service.NewAccountTestService(&scheduledHandlerAccounts{}, nil, nil, nil, nil, nil, nil, nil, &scheduledHandlerQuestions{}, nil)
	h := NewScheduledTestHandler(service.NewScheduledTestService(plans, &scheduledHandlerResults{}, accountTest), nil)
	router := gin.New()
	router.GET("/plans", h.List)
	router.POST("/plans", h.Create)
	router.PUT("/plans/:id", h.Update)
	router.DELETE("/plans/:id", h.Delete)
	router.GET("/accounts/:id/plans", h.ListByAccount)
	router.GET("/plans/:id/results", h.ListResults)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	w := call("POST", "/plans", `{"account_id":1,"model_id":"gpt-5.4","test_question_id":2,"reasoning_effort":"high","cron_expression":"*/5 * * * *","degradation_enabled":true,"degradation_match_text":" 正文\n"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, int64(2), *plans.plan.TestQuestionID)
	require.Contains(t, w.Body.String(), `"degradation_match_mode":"contains"`)
	require.Contains(t, w.Body.String(), `"degradation_on_mismatch":false`)
	w = call("PUT", "/plans/1", `{"degradation_on_mismatch":true,"degradation_match_mode":"regex"}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"degradation_on_mismatch":true`)
	w = call("GET", "/plans?test_question_id=2", "")
	require.Equal(t, 200, w.Code)
	require.Equal(t, int64(2), *plans.filter)
	var list []service.ScheduledTestPlan
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Equal(t, "账号", list[0].AccountName)
	require.Equal(t, "题目", list[0].QuestionTitle)
	require.True(t, list[0].DegradationEnabled)
	require.True(t, list[0].DegradationOnMismatch)
	require.Equal(t, "regex", list[0].DegradationMatchMode)
	require.Equal(t, " 正文\n", list[0].DegradationMatchText)
	w = call("GET", "/accounts/1/plans", "")
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"degradation_on_mismatch":true`)
	require.Contains(t, w.Body.String(), `"degradation_match_mode":"regex"`)
	w = call("PUT", "/plans/1", `{"reasoning_effort":"","enabled":false}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Empty(t, plans.plan.ReasoningEffort)
	require.False(t, plans.plan.Enabled)
	require.NotNil(t, plans.plan.TestQuestionID)
	require.True(t, plans.plan.DegradationEnabled)
	require.True(t, plans.plan.DegradationOnMismatch)
	require.Equal(t, "regex", plans.plan.DegradationMatchMode)
	require.Equal(t, " 正文\n", plans.plan.DegradationMatchText)
	for _, tc := range []struct{ body, message string }{
		{`{"degradation_match_mode":"exact"}`, "仅支持 contains 或 regex"},
		{`{"degradation_match_mode":""}`, "仅支持 contains 或 regex"},
		{`{"degradation_match_mode":null}`, "仅支持 contains 或 regex"},
		{`{"degradation_match_mode":21}`, "仅支持 contains 或 regex"},
		{`{"degradation_match_text":""}`, "必须填写匹配规则"},
		{`{"degradation_match_text":"("}`, "不是有效的 Go RE2 正则表达式"},
		{`{"degradation_match_text":"(?=21)"}`, "不是有效的 Go RE2 正则表达式"},
		{`{"degradation_match_text":"` + strings.Repeat("a", (64<<10)+1) + `"}`, "不能超过 64 KiB"},
	} {
		w = call("PUT", "/plans/1", tc.body)
		require.Equal(t, 400, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.message)
		require.Equal(t, "regex", plans.plan.DegradationMatchMode)
		require.Equal(t, " 正文\n", plans.plan.DegradationMatchText)
	}
	w = call("PUT", "/plans/1", `{"degradation_enabled":false,"degradation_match_text":"","degradation_on_mismatch":false}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.False(t, plans.plan.DegradationEnabled)
	require.False(t, plans.plan.DegradationOnMismatch)
	require.Empty(t, plans.plan.DegradationMatchText)
	w = call("GET", "/plans/1/results", "")
	require.Equal(t, 200, w.Code)
	var results []service.ScheduledTestResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &results))
	require.Equal(t, "gpt-5.4", results[0].ModelID)
	require.Equal(t, "high", results[0].ReasoningEffort)
	require.Len(t, results[0].Media, 1)
	for _, query := range []string{"bad", "0", "-1"} {
		w = call("GET", "/plans?test_question_id="+query, "")
		require.Equal(t, 400, w.Code)
	}
	w = call("POST", "/plans", `{"account_id":1,"cron_expression":"bad"}`)
	require.Equal(t, 400, w.Code)
	w = call("POST", "/plans", `{"account_id":1,"cron_expression":"*/5 * * * *","degradation_match_mode":"regex","degradation_match_text":"["}`)
	require.Equal(t, 400, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "不是有效的 Go RE2 正则表达式")
	w = call("POST", "/plans", `{"account_id":1,"cron_expression":"*/5 * * * *","degradation_enabled":true,"degradation_match_text":"21","degradation_on_mismatch":true}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.True(t, plans.plan.DegradationOnMismatch)
	w = call("POST", "/plans", `{"account_id":1,"cron_expression":"*/5 * * * *","degradation_enabled":true,"degradation_match_mode":"regex","degradation_match_text":"^21$"}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"degradation_match_mode":"regex"`)
	w = call("DELETE", "/plans/1", "")
	require.Equal(t, 200, w.Code)
	require.Nil(t, plans.plan)
}
