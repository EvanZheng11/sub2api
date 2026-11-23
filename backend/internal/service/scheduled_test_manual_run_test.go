//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type manualPlansStub struct {
	ScheduledTestPlanRepository
	mu       sync.Mutex
	plans    map[int64]*ScheduledTestPlan
	locked   map[int64]bool
	claims   int
	claimErr error
	casFail  bool
}

func (r *manualPlansStub) GetByID(_ context.Context, id int64) (*ScheduledTestPlan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.plans[id]
	if p == nil {
		return nil, sql.ErrNoRows
	}
	copy := *p
	return &copy, nil
}

func (r *manualPlansStub) ClaimManualRun(_ context.Context, p *ScheduledTestPlan, _ time.Time) (func(), bool, error) {
	return r.claim(p)
}
func (r *manualPlansStub) ClaimRun(_ context.Context, p *ScheduledTestPlan, _, _ time.Time) (func(), bool, error) {
	return r.claim(p)
}
func (r *manualPlansStub) claim(p *ScheduledTestPlan) (func(), bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.claimErr != nil {
		return nil, false, r.claimErr
	}
	if r.casFail || r.locked[p.ID] {
		return nil, false, nil
	}
	r.locked[p.ID] = true
	r.claims++
	return func() { r.mu.Lock(); defer r.mu.Unlock(); r.locked[p.ID] = false }, true, nil
}

type manualQuestionStub struct {
	entered chan context.Context
	proceed chan struct{}
}

func (q *manualQuestionStub) GetByID(ctx context.Context, _ int64) (*TestQuestion, error) {
	q.entered <- ctx
	select {
	case <-q.proceed:
	case <-ctx.Done():
	}
	return nil, errors.New("测试题目已删除")
}

type manualResultsStub struct {
	ScheduledTestResultRepository
	mu            sync.Mutex
	calls         int
	err           error
	ctxErr        error
	panicOnCreate bool
}

func (r *manualResultsStub) Create(ctx context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.panicOnCreate {
		panic("secret-driver-panic")
	}
	r.calls++
	r.ctxErr = ctx.Err()
	saved := *result
	saved.ID = 42
	return &saved, r.err
}
func (r *manualResultsStub) PruneOldResults(context.Context, int64, int) error { return nil }

func newManualRunner(t *testing.T, pool int) (*ScheduledTestRunnerService, *manualPlansStub, *manualQuestionStub, *manualResultsStub) {
	t.Helper()
	qid := int64(7)
	next := time.Now().Add(time.Hour)
	plans := &manualPlansStub{plans: map[int64]*ScheduledTestPlan{}, locked: map[int64]bool{}}
	for i := int64(1); i <= 3; i++ {
		plans.plans[i] = &ScheduledTestPlan{ID: i, AccountID: 1, TestQuestionID: &qid, ModelID: "gpt-5.4", ReasoningEffort: "high", CronExpression: "*/5 * * * *", MaxResults: 50, NextRunAt: &next}
	}
	q := &manualQuestionStub{entered: make(chan context.Context, 4), proceed: make(chan struct{})}
	accountSvc := &AccountTestService{testQuestions: q}
	results := &manualResultsStub{}
	cfg := &config.Config{}
	cfg.Database.MaxOpenConns = pool
	runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, accountSvc), accountSvc, nil, cfg)
	return runner, plans, q, results
}

func awaitManualRun(t *testing.T, runner *ScheduledTestRunnerService, planID int64, id string) *ScheduledTestRun {
	t.Helper()
	var run *ScheduledTestRun
	require.Eventually(t, func() bool {
		var err error
		run, err = runner.GetRun(planID, id)
		return err == nil && run.Status != "running"
	}, 3*time.Second, time.Millisecond)
	return run
}

func TestScheduledManualDetachedAndDuplicate(t *testing.T) {
	runner, plans, q, results := newManualRunner(t, 4)
	before := *plans.plans[1]
	ctx, cancel := context.WithCancel(context.Background())
	run, err := runner.RunNow(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "running", run.Status)
	bg := <-q.entered
	cancel()
	require.NoError(t, bg.Err(), "后台不继承 HTTP 取消")
	deadline, ok := bg.Deadline()
	require.True(t, ok)
	require.WithinDuration(t, time.Now().Add(5*time.Minute), deadline, time.Second)
	_, err = runner.RunNow(context.Background(), 1)
	require.ErrorIs(t, err, ErrScheduledTestRunConflict)
	_, err = runner.GetRun(2, run.RunID)
	require.ErrorIs(t, err, ErrScheduledTestRunNotFound)
	// 手动占有 PG 锁时，cron 也不能启动。
	runner.runOnePlan(context.Background(), plans.plans[1])
	close(q.proceed)
	finished := awaitManualRun(t, runner, 1, run.RunID)
	require.Equal(t, "completed", finished.Status)
	require.Equal(t, "failed", finished.Result.Status, "测试失败不是系统任务失败")
	require.Equal(t, int64(42), finished.Result.ID)
	require.Equal(t, before.ModelID, finished.Result.ModelID)
	require.Equal(t, before.ReasoningEffort, finished.Result.ReasoningEffort)
	require.Equal(t, *before.TestQuestionID, *finished.Result.TestQuestionID)
	require.Equal(t, before.NextRunAt, plans.plans[1].NextRunAt)
	require.False(t, plans.plans[1].Enabled)
	plans.mu.Lock()
	require.Equal(t, 1, plans.claims)
	require.False(t, plans.locked[1])
	plans.mu.Unlock()
	results.mu.Lock()
	require.Equal(t, 1, results.calls)
	require.NoError(t, results.ctxErr)
	results.mu.Unlock()
}

func TestScheduledManualCronConflictAndCapacity(t *testing.T) {
	runner, plans, q, _ := newManualRunner(t, 2)
	// 模拟另一个实例或 cron 持锁。
	release, claimed, err := plans.ClaimRun(context.Background(), plans.plans[1], time.Now(), time.Now())
	require.NoError(t, err)
	require.True(t, claimed)
	_, err = runner.RunNow(context.Background(), 1)
	require.ErrorIs(t, err, ErrScheduledTestRunConflict)
	release()
	run, err := runner.RunNow(context.Background(), 1)
	require.NoError(t, err)
	<-q.entered
	_, err = runner.RunNow(context.Background(), 1)
	require.ErrorIs(t, err, ErrScheduledTestRunConflict, "重复优先返回 409，不是容量 503")
	_, err = runner.RunNow(context.Background(), 2)
	require.ErrorIs(t, err, ErrScheduledTestRunBusy)
	_, err = runner.RunNow(context.Background(), 999)
	require.ErrorIs(t, err, ErrScheduledTestPlanNotFound)
	close(q.proceed)
	awaitManualRun(t, runner, 1, run.RunID)
}

func TestScheduledManualSeesActiveCronBeforeCapacity(t *testing.T) {
	runner, plans, q, _ := newManualRunner(t, 2)
	done := make(chan struct{})
	go func() { defer close(done); runner.runOnePlan(context.Background(), plans.plans[1]) }()
	<-q.entered
	_, err := runner.RunNow(context.Background(), 1)
	require.ErrorIs(t, err, ErrScheduledTestRunConflict)
	_, err = runner.RunNow(context.Background(), 2)
	require.ErrorIs(t, err, ErrScheduledTestRunBusy)
	close(q.proceed)
	<-done
}

func TestScheduledManualFailuresReleaseCapacity(t *testing.T) {
	for _, mode := range []string{"claim", "cas", "save", "panic"} {
		t.Run(mode, func(t *testing.T) {
			runner, plans, q, results := newManualRunner(t, 2)
			close(q.proceed)
			switch mode {
			case "claim":
				plans.claimErr = errors.New("secret-driver-error")
			case "cas":
				plans.casFail = true
			case "save":
				results.err = errors.New("secret-result-parameter")
			case "panic":
				results.panicOnCreate = true
			}
			run, err := runner.RunNow(context.Background(), 1)
			if mode == "save" || mode == "panic" {
				require.NoError(t, err)
				run = awaitManualRun(t, runner, 1, run.RunID)
				require.Equal(t, "failed", run.Status)
				if mode == "save" {
					require.Equal(t, errScheduledTestSave.Error(), run.Error)
				} else {
					require.Equal(t, errScheduledTestExecute.Error(), run.Error)
				}
				require.Nil(t, run.Result)
			} else {
				require.Error(t, err)
				require.NotContains(t, err.Error(), "secret")
			}
			require.Eventually(t, func() bool { return len(runner.slots) == 0 }, time.Second, time.Millisecond)
			plans.mu.Lock()
			require.False(t, plans.locked[1])
			plans.mu.Unlock()
		})
	}
}

func TestScheduledManualCanceledExecutionStillSavesAndReleases(t *testing.T) {
	runner, plans, q, results := newManualRunner(t, 2)
	plan := plans.plans[1]
	release, claimed, err := plans.ClaimManualRun(context.Background(), plan, time.Now())
	require.NoError(t, err)
	require.True(t, claimed)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer release()
		_, _ = runner.executePlan(ctx, plan, false)
	}()
	<-q.entered
	cancel()
	<-done
	plans.mu.Lock()
	require.False(t, plans.locked[1])
	plans.mu.Unlock()
	results.mu.Lock()
	require.Equal(t, 1, results.calls)
	require.NoError(t, results.ctxErr)
	results.mu.Unlock()
}

func TestScheduledManualConcurrentPosts(t *testing.T) {
	runner, plans, q, _ := newManualRunner(t, 20)
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := []string{}
	conflicts := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run, err := runner.RunNow(context.Background(), 1)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				accepted = append(accepted, run.RunID)
			} else if errors.Is(err, ErrScheduledTestRunConflict) {
				conflicts++
			}
		}()
	}
	wg.Wait()
	require.Len(t, accepted, 1)
	require.Equal(t, 19, conflicts)
	close(q.proceed)
	awaitManualRun(t, runner, 1, accepted[0])
	plans.mu.Lock()
	require.Equal(t, 1, plans.claims)
	plans.mu.Unlock()
}

func TestScheduledManualSavedQuestionAndRecovery(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\ndata: {\"type\":\"response.completed\"}\n\n"))}}
	accountSvc := reasoningTestService(account, upstream)
	qid := int64(7)
	accountSvc.testQuestions = &scheduledQuestionStub{question: &TestQuestion{ID: qid, Type: TestQuestionTypeFile, Prompt: "已保存的服务端题目", Title: "原题目"}}
	plans := &manualPlansStub{plans: map[int64]*ScheduledTestPlan{1: {ID: 1, AccountID: account.ID, TestQuestionID: &qid, ModelID: "gpt-5.4", ReasoningEffort: "high", AutoRecover: true, MaxResults: 50}}, locked: map[int64]bool{}}
	results := &manualResultsStub{}
	repo := &rateLimitClearRepoStub{getByIDAccount: &Account{ID: account.ID, Status: StatusError}}
	recovery := NewRateLimitService(repo, nil, reasoningTestConfig(), nil, &tempUnschedCacheRecorder{})
	runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, accountSvc), accountSvc, recovery, nil)
	run, err := runner.RunNow(context.Background(), 1)
	require.NoError(t, err)
	run = awaitManualRun(t, runner, 1, run.RunID)
	require.Equal(t, "completed", run.Status)
	require.Equal(t, "success", run.Result.Status)
	require.Equal(t, "已保存的服务端题目", run.Result.QuestionPrompt)
	require.Contains(t, string(upstream.lastBody), "已保存的服务端题目")
	require.Contains(t, string(upstream.lastBody), `"effort":"high"`)
	require.Equal(t, 1, repo.clearErrorCalls)
}

func TestScheduledManualRegistryBounds(t *testing.T) {
	runner, _, _, _ := newManualRunner(t, 4)
	now := time.Now()
	runner.jobs["active"] = &scheduledTestJob{ScheduledTestRun: ScheduledTestRun{RunID: "active", Status: "running"}, planID: 1}
	for i := 0; i < 20; i++ {
		id := fmt.Sprint(i)
		runner.jobs[id] = &scheduledTestJob{ScheduledTestRun: ScheduledTestRun{RunID: id, Status: "completed"}, finishedAt: now.Add(time.Duration(i) * time.Millisecond)}
	}
	runner.pruneJobsLocked(now)
	require.Len(t, runner.jobs, scheduledTestCompletedJobs+1)
	require.NotNil(t, runner.jobs["active"])
	runner.pruneJobsLocked(now.Add(scheduledTestJobTTL + time.Second))
	require.Len(t, runner.jobs, 1)
	require.NotNil(t, runner.jobs["active"])
}
