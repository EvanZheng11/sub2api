//go:build unit

package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type scheduledQuestionStub struct {
	question *TestQuestion
	err      error
}

func (s *scheduledQuestionStub) GetByID(context.Context, int64) (*TestQuestion, error) {
	return s.question, s.err
}

type scheduledPlanStub struct {
	ScheduledTestPlanRepository
	mu      sync.Mutex
	claimed bool
	calls   int
	next    time.Time
	plan    *ScheduledTestPlan
}

func (r *scheduledPlanStub) Create(_ context.Context, p *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	r.plan = p
	return p, nil
}
func (r *scheduledPlanStub) Update(_ context.Context, p *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	r.plan = p
	return p, nil
}
func (r *scheduledPlanStub) ClaimRun(_ context.Context, _ *ScheduledTestPlan, _, next time.Time) (func(), bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.claimed {
		return nil, false, nil
	}
	r.claimed = true
	r.calls++
	r.next = next
	return func() { r.mu.Lock(); defer r.mu.Unlock(); r.claimed = false }, true, nil
}

func (r *scheduledPlanStub) ClaimManualRun(ctx context.Context, p *ScheduledTestPlan, now time.Time) (func(), bool, error) {
	return r.ClaimRun(ctx, p, now, time.Time{})
}

type scheduledResultStub struct {
	ScheduledTestResultRepository
	result *ScheduledTestResult
	ctxErr error
	pruned int
}

func (r *scheduledResultStub) Create(ctx context.Context, v *ScheduledTestResult) (*ScheduledTestResult, error) {
	r.ctxErr = ctx.Err()
	r.result = v
	return v, nil
}
func (r *scheduledResultStub) PruneOldResults(_ context.Context, _ int64, keep int) error {
	r.pruned = keep
	return nil
}

func TestScheduledPlanValidationAndLegacy(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	svc := reasoningTestService(account, &httpUpstreamRecorder{})
	svc.testQuestions = &scheduledQuestionStub{question: &TestQuestion{ID: 3, Title: "题目", Prompt: "生成代码", Type: TestQuestionTypeFile}}
	plans := &scheduledPlanStub{}
	s := NewScheduledTestService(plans, &scheduledResultStub{}, svc)
	id := int64(3)
	for _, tc := range []struct {
		name   string
		mutate func(*ScheduledTestPlan)
	}{
		{"账号不存在", func(p *ScheduledTestPlan) { p.AccountID = 999 }},
		{"空模型", func(p *ScheduledTestPlan) { p.ModelID = "" }},
		{"非法模型", func(p *ScheduledTestPlan) { p.ModelID = "bad model" }},
		{"非法题目", func(p *ScheduledTestPlan) { v := int64(-1); p.TestQuestionID = &v }},
		{"非法档位", func(p *ScheduledTestPlan) { p.ReasoningEffort = "banana" }},
		{"非法cron", func(p *ScheduledTestPlan) { p.CronExpression = "bad" }},
		{"永不执行cron", func(p *ScheduledTestPlan) { p.CronExpression = "0 0 31 2 *" }},
		{"超大保留数", func(p *ScheduledTestPlan) { p.MaxResults = 1001 }},
		{"图片模型不能执行文件题", func(p *ScheduledTestPlan) { p.ModelID = "gpt-image-1" }},
		{"启用降级但没有正文", func(p *ScheduledTestPlan) { p.DegradationEnabled = true }},
		{"匹配正文过长", func(p *ScheduledTestPlan) {
			p.DegradationMatchText = strings.Repeat("x", maxTestRecordResponseBytes+1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-5.4", TestQuestionID: &id, CronExpression: "*/5 * * * *"}
			tc.mutate(p)
			_, err := s.CreatePlan(context.Background(), p)
			require.Error(t, err)
			_, err = s.UpdatePlan(context.Background(), p)
			require.Error(t, err)
		})
	}
	legacy, err := s.CreatePlan(context.Background(), &ScheduledTestPlan{AccountID: account.ID, CronExpression: "*/5 * * * *"})
	require.NoError(t, err)
	require.Nil(t, legacy.TestQuestionID)
	require.Equal(t, 50, legacy.MaxResults)
	require.NotNil(t, legacy.NextRunAt)
	p, err := s.CreatePlan(context.Background(), &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-5.4", TestQuestionID: &id, ReasoningEffort: " HIGH ", CronExpression: "*/5 * * * *"})
	require.NoError(t, err)
	require.Equal(t, "high", p.ReasoningEffort)
	svc.testQuestions = &scheduledQuestionStub{err: errors.New("missing")}
	_, err = s.UpdatePlan(context.Background(), p)
	require.ErrorContains(t, err, "测试题目不存在")
	account.Credentials["model_mapping"] = map[string]any{"gpt-5.4": "gpt-5.4"}
	p.ModelID = "not-allowed"
	_, err = s.UpdatePlan(context.Background(), p)
	require.ErrorContains(t, err, "不支持此模型")
}

type scheduledDegradationRepo struct {
	AccountRepository
	AccountDegradationRepository
	degradedIDs []int64
	errorIDs    []int64
	accountErr  string
}

func (r *scheduledDegradationRepo) SetError(_ context.Context, id int64, msg string) error {
	r.errorIDs = append(r.errorIDs, id)
	r.accountErr = msg
	return nil
}

func (r *scheduledDegradationRepo) DegradeAccountOnce(_ context.Context, id int64) (bool, error) {
	r.degradedIDs = append(r.degradedIDs, id)
	return true, nil
}

func TestScheduledDegradationRequiresAutomaticSuccessfulBody(t *testing.T) {
	const matchingBody = " 正文 Answer\n"
	const completed = "data: {\"type\":\"response.completed\"}\n\n"
	const incomplete = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"incomplete\"}}\n\n"
	for _, tc := range []struct {
		name, mode, match, terminal string
		disabled, manual            bool
		failed, wantChange          bool
		alreadyDegraded             bool
	}{
		{name: "contains 命中原文子串且允许跨流块", match: "正文", terminal: completed, wantChange: true},
		{name: "contains 未命中区分大小写", match: "answer", terminal: completed},
		{name: "contains 未命中不会去空格", match: "  正文", terminal: completed},
		{name: "regex 命中", mode: "regex", match: `^ 正文 [A-Z][a-z]+\n$`, terminal: completed, wantChange: true},
		{name: "regex 未命中", mode: "regex", match: `^正文`, terminal: completed},
		{name: "不能把思考算入正文", match: "思考", terminal: completed},
		{name: "手动执行保留原测试行为且不匹配", match: "正文", terminal: incomplete, manual: true},
		{name: "已标记保留原测试行为且不匹配", match: "正文", terminal: incomplete, alreadyDegraded: true},
		{name: "关闭降智保留原测试行为且不匹配", match: "正文", terminal: incomplete, disabled: true},
		{name: "不完整回答命中也不降智", match: "正文", failed: true},
		{name: "结束事件标记不完整也不降智", match: "正文", terminal: incomplete, failed: true},
		{name: "上游报错但正则命中也不降智", mode: "regex", match: "正文", failed: true,
			terminal: "data: {\"type\":\"error\",\"error\":{\"message\":\"上游失败\"}}\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := "data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"思考\"}\n\n" +
				"data: {\"type\":\"response.output_text.delta\",\"delta\":\" 正\"}\n\n" +
				"data: {\"type\":\"response.output_text.delta\",\"delta\":\"文 Answer\\n\"}\n\n" + tc.terminal
			matchMode := tc.mode
			if matchMode == "" {
				matchMode = scheduledTestDegradationMatchContains
			}
			account := reasoningTestOpenAIAccount()
			account.Degraded = tc.alreadyDegraded
			svc := reasoningTestService(account, &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(stream)),
			}})
			repo := &scheduledDegradationRepo{AccountRepository: svc.accountRepo}
			svc.accountRepo = repo
			plan := &ScheduledTestPlan{ID: 1, AccountID: account.ID, ModelID: "gpt-5.4", CronExpression: "* * * * *",
				Enabled: true, MaxResults: 50, DegradationEnabled: !tc.disabled, DegradationMatchMode: matchMode, DegradationMatchText: tc.match}
			plans := &manualPlansStub{plans: map[int64]*ScheduledTestPlan{plan.ID: plan}, locked: map[int64]bool{}}
			results := &scheduledResultStub{}
			runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, svc), svc, nil, nil)
			ctx := context.Background()
			if tc.manual {
				run, err := runner.RunNow(ctx, plan.ID)
				require.NoError(t, err)
				require.Equal(t, "completed", awaitManualRun(t, runner, plan.ID, run.RunID).Status)
			} else {
				runner.runOnePlan(ctx, plan)
			}
			require.NotNil(t, results.result)
			require.Equal(t, matchingBody, results.result.ResponseText)
			if tc.failed {
				require.Equal(t, TestRecordStatusFailed, results.result.Status)
			} else {
				require.Equal(t, TestRecordStatusSuccess, results.result.Status)
			}
			if tc.wantChange {
				require.Equal(t, []int64{account.ID}, repo.degradedIDs)
			} else {
				require.Empty(t, repo.degradedIDs)
			}
		})
	}
}

func TestScheduledDegradationOnMismatch(t *testing.T) {
	const completed = "data: {\"type\":\"response.completed\"}\n\n"
	for _, tc := range []struct {
		name, text, terminal, failure string
		mode, rule                    string
		manual, degraded, disabled    bool
		wantDegrade, unauthorized     bool
	}{
		{name: "正确答案", text: "21", terminal: completed},
		{name: "错误答案", text: "29", terminal: completed, wantDegrade: true},
		{name: "正确答案含前缀", text: "答案是21", terminal: completed},
		{name: "regex 命中", mode: "regex", rule: `^答案是\d+$`, text: "答案是21", terminal: completed},
		{name: "regex 未命中", mode: "regex", rule: `^21$`, text: "29", terminal: completed, wantDegrade: true},
		{name: "手动执行", text: "29", terminal: completed, manual: true},
		{name: "跳过已标记", text: "29", terminal: completed, degraded: true},
		{name: "总开关关闭", text: "29", terminal: completed, disabled: true},
		{name: "真实401处理分支", unauthorized: true, failure: "API returned 401"},
		{name: "部分正文后上游出错", text: "29", terminal: "data: {\"type\":\"error\",\"error\":{\"message\":\"upstream failed\"}}\n\n", failure: "upstream failed"},
		{name: "缺少流结束事件", text: "29", failure: "before response.completed"},
		{name: "上游明确返回不完整", text: "29", terminal: "data: {\"type\":\"response.incomplete\"}\n\n", failure: "did not complete normally"},
		{name: "保存正文被截断", text: strings.Repeat("x", maxTestRecordResponseBytes+1), terminal: completed, failure: "结果未完整保存"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode, rule := tc.mode, tc.rule
			if mode == "" {
				mode, rule = scheduledTestDegradationMatchContains, "21"
			}
			stream := "data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"thinking\"}\n\n" +
				fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%q}\n\n", tc.text) + tc.terminal
			resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(stream))}
			if tc.unauthorized {
				resp = newJSONResponse(401, `{"error":{"message":"invalid credentials"}}`)
			}
			account := reasoningTestOpenAIAccount()
			account.Degraded = tc.degraded
			upstream := &httpUpstreamRecorder{resp: resp}
			svc := reasoningTestService(account, upstream)
			q := &TestQuestion{ID: 3, Title: "算术", Prompt: "只回答 3×7 的结果", Type: TestQuestionTypeText}
			svc.testQuestions = &scheduledQuestionStub{question: q}
			repo := &scheduledDegradationRepo{AccountRepository: svc.accountRepo}
			svc.accountRepo = repo
			plan := &ScheduledTestPlan{ID: 1, AccountID: account.ID, ModelID: "gpt-5.4", CronExpression: "* * * * *",
				TestQuestionID: &q.ID, Enabled: true, MaxResults: 50, DegradationEnabled: !tc.disabled,
				DegradationMatchMode: mode, DegradationMatchText: rule, DegradationOnMismatch: true}
			plans := &manualPlansStub{plans: map[int64]*ScheduledTestPlan{plan.ID: plan}, locked: map[int64]bool{}}
			results := &scheduledResultStub{}
			runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, svc), svc, nil, nil)
			ctx := context.Background()
			if tc.manual {
				run, err := runner.RunNow(ctx, plan.ID)
				require.NoError(t, err)
				require.Equal(t, "completed", awaitManualRun(t, runner, plan.ID, run.RunID).Status)
			} else {
				runner.runOnePlan(ctx, plan)
			}
			require.NotNil(t, results.result)
			require.Equal(t, q.Prompt, gjson.GetBytes(upstream.lastBody, "input.0.content.0.text").String())
			require.Equal(t, tc.text[:min(len(tc.text), maxTestRecordResponseBytes)], results.result.ResponseText)
			if tc.failure == "" {
				require.Equal(t, TestRecordStatusSuccess, results.result.Status)
			} else {
				require.Equal(t, TestRecordStatusFailed, results.result.Status)
				require.Contains(t, results.result.ErrorMessage, tc.failure)
			}
			if tc.wantDegrade {
				require.Equal(t, []int64{account.ID}, repo.degradedIDs)
			} else {
				require.Empty(t, repo.degradedIDs)
			}
			if tc.unauthorized {
				require.Equal(t, []int64{account.ID}, repo.errorIDs)
				require.Contains(t, repo.accountErr, "Authentication failed (401)")
			} else {
				require.Empty(t, repo.errorIDs)
			}
		})
	}
}

func TestScheduledMismatchRequiresCompleteProtocolAnswer(t *testing.T) {
	svc := &AccountTestService{}
	claudeText := "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"29\"}}\n\n"
	geminiText := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"29\"}]}}]}\n\n"
	chatText := "data: {\"choices\":[{\"delta\":{\"content\":\"29\"}}]}\n\n"
	for _, tc := range []struct {
		name, input, failure string
		process              func(*gin.Context, io.Reader) error
	}{
		{"Claude提前结束", claudeText, "before message_stop", svc.processClaudeStream},
		{"Claude正常结束", claudeText + "data: {\"type\":\"message_stop\"}\n\n", "", svc.processClaudeStream},
		{"Claude达到上限", claudeText + "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\n", "truncated", svc.processClaudeStream},
		{"自适应Claude达到上限", claudeText + "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\n", "truncated", svc.processCNProviderAdaptiveAnthropicStream},
		{"Gemini提前结束", geminiText, "before finishReason", svc.processGeminiStream},
		{"Gemini正常结束", geminiText + "data: {\"candidates\":[{\"finishReason\":\"STOP\"}]}\n\n", "", svc.processGeminiStream},
		{"Gemini达到上限", geminiText + "data: {\"candidates\":[{\"finishReason\":\"MAX_TOKENS\"}]}\n\n", "did not complete normally", svc.processGeminiStream},
		{"Chat提前结束", chatText + "data: [DONE]\n\n", "before finish_reason", svc.processOpenAIChatCompletionsStream},
		{"Chat正常结束", chatText + "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "", svc.processOpenAIChatCompletionsStream},
		{"Chat达到上限", chatText + "data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\n", "did not complete normally", svc.processOpenAIChatCompletionsStream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/internal/scheduled-test", nil)
			c.Set(accountTestBackgroundKey, true)
			capture := &scheduledTestCapture{recorder: newAccountTestRecorder(TestRecordInput{}, time.Now()), requireCompleteAnswer: true}
			c.Set(scheduledTestCaptureKey, capture)
			err := tc.process(c, strings.NewReader(tc.input))
			result, _ := capture.recorder.finish(time.Now())
			require.Equal(t, "29", result.ResponseText)
			if tc.failure != "" {
				require.ErrorContains(t, err, tc.failure)
				require.Equal(t, TestRecordStatusFailed, result.Status)
			} else {
				require.NoError(t, err)
				require.Equal(t, TestRecordStatusSuccess, result.Status)
			}
		})
	}
}

func TestScheduledDegradationComparesAdaptiveAnswersSeparately(t *testing.T) {
	for _, tc := range []struct {
		name, last, mode, rule string
		onMismatch, want       bool
	}{
		{"全答对", "21", "contains", "21", true, false},
		{"一个答错", "29", "contains", "21", true, true},
		{"不跨端点命中 contains", "29", "contains", "2121", false, false},
		{"不跨端点命中 regex", "29", "regex", `^2121`, false, false},
		{"单个端点独立命中 regex", "29", "regex", `^29$`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := adaptiveCNAccountTestAccount(301, PlatformDeepseek)
			replaceText := func(resp *http.Response, old, replacement string) *http.Response {
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				copy := *resp
				copy.Body = io.NopCloser(strings.NewReader(strings.ReplaceAll(string(body), old, replacement)))
				return &copy
			}
			svc, upstream := adaptiveCNAccountTestService(account,
				replaceText(adaptiveCNChatTestResponse(), "chat ok", "21"),
				replaceText(adaptiveCNAnthropicTestResponse(), "anthropic ok", "21"),
				replaceText(adaptiveCNResponsesTestResponse(), "responses ok", tc.last))
			result, err := svc.RunScheduledTest(context.Background(), &ScheduledTestPlan{
				AccountID: account.ID, ModelID: "deepseek-flash",
				DegradationEnabled: true, DegradationOnMismatch: tc.onMismatch, DegradationMatchMode: tc.mode, DegradationMatchText: tc.rule,
			})
			require.NoError(t, err)
			require.Equal(t, TestRecordStatusSuccess, result.Status, result.ErrorMessage)
			require.Len(t, upstream.requests, 3)
			require.Equal(t, "2121"+tc.last, result.ResponseText)
			require.Equal(t, tc.want, result.shouldDegrade)
		})
	}
}

func TestScheduledMismatchBedrockUsesCompleteAnswer(t *testing.T) {
	for _, stop := range []string{"end_turn", "max_tokens"} {
		t.Run(stop, func(t *testing.T) {
			account := reasoningTestClaudeAccount()
			account.Type = AccountTypeBedrock
			account.Credentials["auth_mode"] = "apikey"
			account.Credentials["aws_region"] = "us-east-1"
			upstream := &httpUpstreamRecorder{resp: newJSONResponse(200, fmt.Sprintf(
				`{"stop_reason":%q,"content":[{"type":"thinking","thinking":"29"},{"type":"text","text":"2"},{"type":"text","text":"1"}]}`, stop))}
			svc := reasoningTestService(account, upstream)
			result, err := svc.RunScheduledTest(context.Background(), &ScheduledTestPlan{
				AccountID: account.ID, ModelID: "claude-sonnet-4-6",
				DegradationEnabled: true, DegradationOnMismatch: true, DegradationMatchMode: "contains", DegradationMatchText: "21",
			})
			require.NoError(t, err)
			require.False(t, result.shouldDegrade)
			if stop == "max_tokens" {
				require.Equal(t, TestRecordStatusFailed, result.Status)
				require.Contains(t, result.ErrorMessage, "truncated")
			} else {
				require.Equal(t, TestRecordStatusSuccess, result.Status, result.ErrorMessage)
				require.Equal(t, "21", result.ResponseText)
			}
		})
	}
}

func TestScheduledExecutionTextFileAndSnapshot(t *testing.T) {
	for _, kind := range []string{TestQuestionTypeText, TestQuestionTypeFile} {
		t.Run(kind, func(t *testing.T) {
			account := reasoningTestOpenAIAccount()
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(
				"data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"secret thinking\"}\n\n" +
					"data: {\"type\":\"response.output_text.delta\",\"delta\":\"```svg\\n<svg/>\\n```\"}\n\n" +
					"data: {\"type\":\"response.completed\"}\n\n"))}}
			svc := reasoningTestService(account, upstream)
			q := &TestQuestion{ID: 3, Title: "原题目", Prompt: "真实服务端提示词", Type: kind}
			svc.testQuestions = &scheduledQuestionStub{question: q}
			id := q.ID
			plan := &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-5.4", ReasoningEffort: "high", TestQuestionID: &id}
			result, err := svc.RunScheduledTest(context.Background(), plan)
			require.NoError(t, err)
			require.Equal(t, "success", result.Status)
			require.Equal(t, "```svg\n<svg/>\n```", result.ResponseText)
			require.NotContains(t, result.ResponseText, "thinking")
			require.Equal(t, q.Prompt, gjson.GetBytes(upstream.lastBody, "input.0.content.0.text").String())
			require.Equal(t, "high", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
			q.Title = "改题目"
			q.Prompt = "改提示词"
			plan.ReasoningEffort = "low"
			id = 99
			require.Equal(t, "原题目", result.QuestionTitle)
			require.Equal(t, "真实服务端提示词", result.QuestionPrompt)
			require.Equal(t, int64(3), *result.TestQuestionID)
			require.Equal(t, "high", result.ReasoningEffort)
		})
	}
}

func TestScheduledExecutionImageAndFailure(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	upstream := &httpUpstreamRecorder{resp: newJSONResponse(200, `{"data":[{"b64_json":"QUJD"}]}`)}
	svc := reasoningTestService(account, upstream)
	id := int64(8)
	q := &TestQuestion{ID: id, Title: "图片", Prompt: "画一个苹果", Type: TestQuestionTypeImage}
	svc.testQuestions = &scheduledQuestionStub{question: q}
	p := &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-image-1", ReasoningEffort: "high", TestQuestionID: &id}
	result, err := svc.RunScheduledTest(context.Background(), p)
	require.NoError(t, err)
	require.Equal(t, "success", result.Status)
	require.Equal(t, q.Prompt, gjson.GetBytes(upstream.lastBody, "prompt").String())
	require.Len(t, result.Media, 1)
	require.Equal(t, "image", result.Media[0].Type)
	require.Contains(t, result.Media[0].URL, "QUJD")
	require.Contains(t, upstream.lastReq.URL.Path, "images/generations")
	upstream.resp = newJSONResponse(400, `{"error":{"message":"mock upstream failure"}}`)
	result, err = svc.RunScheduledTest(context.Background(), p)
	require.NoError(t, err)
	require.Equal(t, "failed", result.Status)
	require.Contains(t, result.ErrorMessage, "mock upstream failure")
	require.Equal(t, "图片", result.QuestionTitle)
	svc.testQuestions = &scheduledQuestionStub{err: errors.New("missing")}
	result, err = svc.RunScheduledTest(context.Background(), p)
	require.NoError(t, err)
	require.Equal(t, "failed", result.Status)
	require.Contains(t, result.ErrorMessage, "测试题目不存在")
}

func TestScheduledExecutionGrokRemoteImageIsNotSuccess(t *testing.T) {
	account := &Account{ID: 13, Name: "grok-test", Platform: PlatformGrok, Type: AccountTypeOAuth, Status: StatusActive,
		Credentials: map[string]any{"access_token": "grok-test-token", "refresh_token": "grok-test-refresh", "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}
	repo := &mockAccountRepoForGemini{accountsByID: map[int64]*Account{account.ID: account}}
	for _, response := range []string{`{"data":[{"url":"https://example.invalid/result.png?token=private"}]}`, `{"data":[{}]}`} {
		upstream := &httpUpstreamRecorder{resp: newJSONResponse(200, response)}
		id := int64(8)
		svc := &AccountTestService{accountRepo: repo, grokTokenProvider: NewGrokTokenProvider(repo, nil), httpUpstream: upstream,
			testBilling: &accountTestBillingStub{}, testQuestions: &scheduledQuestionStub{question: &TestQuestion{ID: id, Title: "生图题", Prompt: "画一只鸟", Type: TestQuestionTypeImage}}}
		result, err := svc.RunScheduledTest(context.Background(), &ScheduledTestPlan{AccountID: account.ID, ModelID: "grok-imagine-image", TestQuestionID: &id})
		require.NoError(t, err)
		require.Equal(t, TestRecordStatusFailed, result.Status)
		require.Empty(t, result.Media)
		require.Contains(t, result.ErrorMessage, "结果未完整保存")
		require.NotContains(t, result.ErrorMessage, "private")
	}
}

func TestScheduledExecutionTruncatedOutputIsNotSuccess(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"" + strings.Repeat("x", maxTestRecordResponseBytes+10) + "\"}\n\n" +
			"data: {\"type\":\"response.completed\"}\n\n"))}}
	svc := reasoningTestService(account, upstream)
	result, err := svc.RunScheduledTest(context.Background(), &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-5.4"})
	require.NoError(t, err)
	require.Equal(t, TestRecordStatusFailed, result.Status)
	require.Len(t, result.ResponseText, maxTestRecordResponseBytes)
	require.Contains(t, result.ErrorMessage, "结果未完整保存")
}

func TestScheduledExecutionLegacyConnectivity(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"legacy probe"}}`)}
	svc := reasoningTestService(account, upstream)
	result, err := svc.RunScheduledTest(context.Background(), &ScheduledTestPlan{AccountID: account.ID, ModelID: "gpt-5.4"})
	require.NoError(t, err)
	require.Equal(t, "hi", gjson.GetBytes(upstream.lastBody, "input.0.content.0.text").String())
	require.False(t, gjson.GetBytes(upstream.lastBody, "reasoning").Exists())
	require.Nil(t, result.TestQuestionID)
}

func TestScheduledRunnerAutoRecovery(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		account := reasoningTestOpenAIAccount()
		upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\ndata: {\"type\":\"response.completed\"}\n\n"))}}
		svc := reasoningTestService(account, upstream)
		plans, results := &scheduledPlanStub{}, &scheduledResultStub{}
		repo := &rateLimitClearRepoStub{getByIDAccount: &Account{ID: account.ID, Status: StatusError}}
		recovery := NewRateLimitService(repo, nil, reasoningTestConfig(), nil, &tempUnschedCacheRecorder{})
		runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, svc), svc, recovery, nil)
		runner.runOnePlan(context.Background(), &ScheduledTestPlan{ID: 2, AccountID: account.ID, ModelID: "gpt-5.4", CronExpression: "* * * * *", AutoRecover: enabled, MaxResults: 50})
		require.Equal(t, "success", results.result.Status)
		if enabled {
			require.Equal(t, 1, repo.clearErrorCalls)
		} else {
			require.Zero(t, repo.getByIDCalls)
		}
	}
}

func TestScheduledCaptureMediaBoundsAndThinking(t *testing.T) {
	c := &scheduledTestCapture{recorder: newAccountTestRecorder(TestRecordInput{}, time.Now())}
	c.capture(TestEvent{Type: "thinking", Text: "不要存储"})
	c.capture(TestEvent{Type: "content", Text: "正文"})
	for _, url := range []string{"https://example.com/image?token=secret", "data:image/svg+xml;base64,PHN2Zy8+", "data:image/png;base64,??"} {
		c.capture(TestEvent{Type: "image", ImageURL: url})
	}
	require.Empty(t, c.media)
	for i := 0; i < 10; i++ {
		c.capture(TestEvent{Type: "image", ImageURL: "data:image/png;base64,QUJD"})
	}
	require.Len(t, c.media, 8)
	input, _ := c.recorder.finish(time.Now())
	require.Equal(t, "正文", input.ResponseText)
	c = &scheduledTestCapture{recorder: newAccountTestRecorder(TestRecordInput{}, time.Now())}
	huge := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(make([]byte, maxAccountTestMediaBytes))
	for i := 0; i < 3; i++ {
		c.capture(TestEvent{Type: "audio", AudioURL: huge})
	}
	require.Len(t, c.media, 2)
	require.Equal(t, maxScheduledTestMediaTotalBytes, c.mediaBytes)
	c = &scheduledTestCapture{recorder: newAccountTestRecorder(TestRecordInput{}, time.Now()), account: reasoningTestOpenAIAccount()}
	c.capture(TestEvent{Type: "video", VideoURL: "data:video/mp4;base64,QUJD"})
	c.capture(TestEvent{Type: "audio", AudioURL: "data:audio/wav;base64,QUJD"})
	require.Len(t, c.media, 2)
	c.capture(TestEvent{Type: "error", Error: "upstream echoed sk-openai-test"})
	input, _ = c.recorder.finish(time.Now())
	require.NotContains(t, input.ErrorMessage, "sk-openai-test")
	c.capture(TestEvent{Type: "content", Text: strings.Repeat("中", maxTestRecordResponseBytes)})
	input, _ = c.recorder.finish(time.Now())
	require.LessOrEqual(t, len(input.ResponseText), maxTestRecordResponseBytes)
}

func TestScheduledRunnerClaimsBeforeFailureAndPersistsCanceledContext(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	svc := reasoningTestService(account, &httpUpstreamRecorder{})
	id := int64(3)
	svc.testQuestions = &scheduledQuestionStub{err: errors.New("deleted")}
	plans := &scheduledPlanStub{}
	results := &scheduledResultStub{}
	runner := NewScheduledTestRunnerService(plans, NewScheduledTestService(plans, results, svc), svc, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner.runOnePlan(ctx, &ScheduledTestPlan{ID: 2, AccountID: account.ID, ModelID: "gpt-5.4", TestQuestionID: &id, CronExpression: "* * * * *", MaxResults: 50})
	require.Equal(t, 1, plans.calls)
	require.True(t, plans.next.After(time.Now()))
	require.False(t, plans.claimed)
	require.NotNil(t, results.result)
	require.Equal(t, "failed", results.result.Status)
	require.NoError(t, results.ctxErr)
	require.Equal(t, 50, results.pruned)
	// 已被其他执行者锁住时，不执行或写入任何新结果。
	plans.claimed = true
	results.result = nil
	runner.runOnePlan(context.Background(), &ScheduledTestPlan{ID: 2, CronExpression: "* * * * *"})
	require.Nil(t, results.result)
	require.Equal(t, 1, plans.calls)
}
