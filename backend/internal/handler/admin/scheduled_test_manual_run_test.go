//go:build unit

package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type handlerManualPlans struct {
	service.ScheduledTestPlanRepository
	conflict bool
}

func (p *handlerManualPlans) GetByID(_ context.Context, id int64) (*service.ScheduledTestPlan, error) {
	if id == 999 {
		return nil, sql.ErrNoRows
	}
	qid := int64(7)
	return &service.ScheduledTestPlan{ID: id, AccountID: 1, ModelID: "gpt-5.4", TestQuestionID: &qid, MaxResults: 50}, nil
}
func (p *handlerManualPlans) ClaimManualRun(context.Context, *service.ScheduledTestPlan, time.Time) (func(), bool, error) {
	return func() {}, !p.conflict, nil
}

type handlerManualQuestions struct{ proceed chan struct{} }

func (q *handlerManualQuestions) GetByID(context.Context, int64) (*service.TestQuestion, error) {
	<-q.proceed
	return nil, errors.New("题目已删除")
}

type handlerManualResults struct {
	service.ScheduledTestResultRepository
	fail bool
}

func (r *handlerManualResults) Create(_ context.Context, v *service.ScheduledTestResult) (*service.ScheduledTestResult, error) {
	if r.fail {
		return nil, errors.New("secret storage parameter")
	}
	saved := *v
	saved.ID = 8
	return &saved, nil
}
func (r *handlerManualResults) PruneOldResults(context.Context, int64, int) error { return nil }

func TestScheduledManualHandlerContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, saveFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "测试失败但正常完成", true: "系统保存失败"}[saveFailure], func(t *testing.T) {
			plans := &handlerManualPlans{}
			q := &handlerManualQuestions{proceed: make(chan struct{})}
			var once sync.Once
			t.Cleanup(func() { once.Do(func() { close(q.proceed) }) })
			accountSvc := service.NewAccountTestService(nil, nil, nil, nil, nil, nil, nil, nil, q, nil)
			scheduledSvc := service.NewScheduledTestService(plans, &handlerManualResults{fail: saveFailure}, accountSvc)
			cfg := &config.Config{}
			cfg.Database.MaxOpenConns = 2
			runner := service.NewScheduledTestRunnerService(plans, scheduledSvc, accountSvc, nil, cfg)
			h := NewScheduledTestHandler(scheduledSvc, runner)
			router := gin.New()
			router.POST("/plans/:id/run", h.RunNow)
			router.GET("/plans/:id/runs/:run_id", h.GetRun)
			call := func(method, path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
				return w
			}
			require.Equal(t, 404, call("POST", "/plans/999/run").Code)
			plans.conflict = true
			require.Equal(t, 409, call("POST", "/plans/1/run").Code)
			plans.conflict = false
			w := call("POST", "/plans/1/run")
			require.Equal(t, 202, w.Code, w.Body.String())
			var started service.ScheduledTestRun
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &started))
			require.NotEmpty(t, started.RunID)
			require.Equal(t, "running", started.Status)
			require.Nil(t, started.Result)
			require.Equal(t, 409, call("POST", "/plans/1/run").Code)
			require.Equal(t, 503, call("POST", "/plans/2/run").Code)
			path := "/plans/1/runs/" + started.RunID
			w = call("GET", path)
			require.Equal(t, 200, w.Code)
			require.Contains(t, w.Body.String(), `"status":"running"`)
			require.Equal(t, 404, call("GET", "/plans/2/runs/"+started.RunID).Code)
			require.Equal(t, 404, call("GET", "/plans/1/runs/unknown").Code)
			require.Equal(t, 400, call("POST", "/plans/0/run").Code)
			once.Do(func() { close(q.proceed) })
			var completed service.ScheduledTestRun
			require.Eventually(t, func() bool {
				w = call("GET", path)
				_ = json.Unmarshal(w.Body.Bytes(), &completed)
				return completed.Status != "running"
			}, time.Second, time.Millisecond)
			if saveFailure {
				require.Equal(t, "failed", completed.Status)
				require.NotEmpty(t, completed.Error)
				require.NotContains(t, completed.Error, "secret")
				require.Nil(t, completed.Result)
			} else {
				require.Equal(t, "completed", completed.Status)
				require.Equal(t, "failed", completed.Result.Status)
				require.Equal(t, int64(8), completed.Result.ID)
			}
		})
	}
}
