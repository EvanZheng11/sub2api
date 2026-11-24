package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/util/logredact"
	"github.com/gin-gonic/gin"
)

const scheduledTestCaptureKey = "scheduled_test_capture"

// 独立于题库历史，最多 8 项、每项 8 MiB、总解码后 16 MiB；仅保留 data URL。
// 远程 URL 可能含签名/令牌且不可保证长久有效，不能直接进入持久结果。
const maxScheduledTestMediaTotalBytes = 16 << 20

type scheduledTestCapture struct {
	recorder              *accountTestRecorder
	media                 []ScheduledTestMedia
	mediaBytes            int
	model                 string
	account               *Account
	incomplete            bool
	requireCompleteAnswer bool
	answerEnds            []int
}

func scheduledTestAnswerCapture(c *gin.Context) *scheduledTestCapture {
	value, _ := c.Get(scheduledTestCaptureKey)
	capture, _ := value.(*scheduledTestCapture)
	if capture != nil && capture.requireCompleteAnswer {
		return capture
	}
	return nil
}

func scheduledTestRequiresCompleteAnswer(c *gin.Context) bool {
	return scheduledTestAnswerCapture(c) != nil
}

// 多端点的历史正文合并展示，但任一端点独立满足触发条件即可降智。
func (r *scheduledTestCapture) matchesDegradationCondition(text string, match func(string) bool, onMismatch bool) bool {
	start := 0
	for _, end := range r.answerEnds {
		if match(text[start:end]) != onMismatch {
			return true
		}
		start = end
	}
	return match(text[start:]) != onMismatch
}

func (r *scheduledTestCapture) capture(event TestEvent) {
	if event.Type == "error" {
		event.Error = logredact.RedactText(event.Error, "api_key", "authorization")
		if r.account != nil {
			for _, key := range []string{"api_key", "access_token", "refresh_token", "id_token", "session_key", "cookie", "agent_private_key"} {
				if secret := r.account.GetCredential(key); secret != "" {
					event.Error = strings.ReplaceAll(event.Error, secret, "[redacted]")
				}
			}
		}
		event.Error, _ = truncateTestRecordResponse(event.Error)
	}
	if event.Type != "image" && event.Type != "audio" && event.Type != "video" {
		if event.Type == "content" {
			remaining := maxTestRecordResponseBytes - r.recorder.text.Len()
			if len(event.Text) > remaining {
				r.incomplete = true
				event.Text = strings.ToValidUTF8(event.Text[:remaining], "")
			}
		}
		r.recorder.capture(event)
	}
	if event.Type == "test_start" && event.Model != "" {
		r.model = event.Model
	}
	var raw string
	switch event.Type {
	case "image":
		raw = event.ImageURL
	case "audio":
		raw = event.AudioURL
	case "video":
		raw = event.VideoURL
	default:
		return
	}
	if len(r.media) >= maxTestRecordMediaFiles || validateAccountTestDataURL(raw, event.Type+"/") != nil {
		r.incomplete = true
		return
	}
	data, mime, err := decodeAccountTestDataURL(raw)
	if err != nil || len(data) == 0 || len(data) > maxAccountTestMediaBytes || r.mediaBytes+len(data) > maxScheduledTestMediaTotalBytes {
		r.incomplete = true
		return
	}
	// 禁止 SVG 等可执行文档 MIME，复用已有媒体白名单中的被动格式。
	mime = strings.ToLower(mime)
	if _, ok := testRecordMediaExtensions[mime]; !ok || mime == "image/svg+xml" {
		r.incomplete = true
		return
	}
	r.mediaBytes += len(data)
	r.media = append(r.media, ScheduledTestMedia{Type: event.Type, MimeType: mime, URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)})
}

func (s *AccountTestService) scheduledQuestion(ctx context.Context, id int64) (*TestQuestion, error) {
	if id <= 0 || s.testQuestions == nil {
		return nil, fmt.Errorf("测试题目不可用")
	}
	q, err := s.testQuestions.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("测试题目不存在: %w", err)
	}
	if q == nil || !IsValidTestQuestionType(q.Type) || strings.TrimSpace(q.Prompt) == "" {
		return nil, fmt.Errorf("测试题目无效")
	}
	return q, nil
}

// 既有测试器按映射后的模型推断媒体能力，拒绝已知题型/模型错配，避免后台持续收费。
func validateScheduledQuestionModel(account *Account, model string, q *TestQuestion) error {
	mapped := account.GetMappedModel(model)
	image := (account.IsOpenAI() && isOpenAIImageModel(mapped)) ||
		((account.IsGemini() || account.Platform == PlatformAntigravity) && isImageGenerationModel(mapped)) ||
		(account.IsGrok() && isGrokImageGenerationModel(mapped))
	if (q.Type == TestQuestionTypeImage) != image {
		return fmt.Errorf("题目类型与模型不匹配：图片题需选择支持生图的模型，文本/文件题需选择文本模型")
	}
	if account.IsGrok() && isGrokVideoGenerationModel(mapped) {
		return fmt.Errorf("文本/文件题不能使用视频生成模型")
	}
	return nil
}

func scheduledQuestionMode(q *TestQuestion) string {
	if q.Type == TestQuestionTypeImage {
		return AccountTestModeGrokImage
	}
	return AccountTestModeDefault
}

// RunScheduledTest 使用服务器题库提示词，不写入每题仅保留 20 条的普通测试历史。
func (s *AccountTestService) RunScheduledTest(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestResult, error) {
	return s.runScheduledTest(ctx, plan, true)
}

func (s *AccountTestService) runScheduledTest(ctx context.Context, plan *ScheduledTestPlan, automatic bool) (*ScheduledTestResult, error) {
	started := time.Now()
	result := &ScheduledTestResult{ModelID: plan.ModelID, ReasoningEffort: plan.ReasoningEffort,
		AccountName: plan.AccountName, Status: TestRecordStatusFailed, StartedAt: started, Media: []ScheduledTestMedia{}}
	if plan.TestQuestionID != nil {
		id := *plan.TestQuestionID
		result.TestQuestionID = &id
	}
	finishError := func(err error) (*ScheduledTestResult, error) {
		result.FinishedAt = time.Now()
		result.LatencyMs = result.FinishedAt.Sub(started).Milliseconds()
		result.ErrorMessage = err.Error()
		return result, nil
	}
	prompt, mode := "", AccountTestModeDefault
	var question *TestQuestion
	if result.TestQuestionID != nil {
		q, err := s.scheduledQuestion(ctx, *result.TestQuestionID)
		if err != nil {
			return finishError(err)
		}
		result.QuestionTitle, result.QuestionPrompt, result.QuestionType = q.Title, q.Prompt, q.Type
		prompt, mode = q.Prompt, scheduledQuestionMode(q)
		question = q
	}
	// 执行时再校验一次账号/模型，账号或题库修改后不发送已知非法的付费请求。
	account, err := s.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil {
		return finishError(fmt.Errorf("账号不存在"))
	}
	result.AccountName = account.Name
	if question != nil {
		if err := validateScheduledQuestionModel(account, plan.ModelID, question); err != nil {
			return finishError(err)
		}
	}
	if plan.ModelID != "" && !account.IsModelSupported(plan.ModelID) {
		return finishError(fmt.Errorf("账号不支持此模型"))
	}
	effort, err := resolveAccountTestReasoningEffort(account, plan.ModelID, mode, plan.ReasoningEffort)
	if err != nil {
		return finishError(err)
	}
	result.ReasoningEffort = effort
	var match func(string) bool
	if automatic && !account.Degraded && plan.DegradationEnabled {
		match, err = scheduledTestDegradationMatcher(plan.DegradationMatchMode, plan.DegradationMatchText, true)
		if err != nil {
			logger.LegacyPrintf("service.scheduled_test_runner", "[ScheduledTestRunner] plan=%d 降智规则无效，跳过判断: %v", plan.ID, err)
		}
	}
	capture := &scheduledTestCapture{
		recorder: newAccountTestRecorder(TestRecordInput{}, started),
		media:    []ScheduledTestMedia{}, account: account,
		requireCompleteAnswer: match != nil,
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/internal/scheduled-test", nil).WithContext(ctx)
	c.Set(accountTestBackgroundKey, true)
	c.Set(scheduledTestCaptureKey, capture)
	err = s.TestAccountConnection(c, plan.AccountID, plan.ModelID, prompt, mode, AccountTestOptions{ReasoningEffort: effort})
	if err != nil {
		capture.capture(TestEvent{Type: "error", Error: err.Error()})
	}
	input, _ := capture.recorder.finish(time.Now())
	result.Status, result.ResponseText, result.ErrorMessage = input.Status, input.ResponseText, input.ErrorMessage
	result.LatencyMs, result.FinishedAt, result.Media = input.LatencyMs, input.FinishedAt, capture.media
	// 上游调用成功不代表结果已完整保存；显式标错，防止空图片或截断文件被误当成功。
	if capture.incomplete || (question != nil && question.Type == TestQuestionTypeImage && result.Status == TestRecordStatusSuccess && len(result.Media) == 0) {
		result.Status = TestRecordStatusFailed
		if result.ErrorMessage != "" {
			result.ErrorMessage += "\n"
		}
		result.ErrorMessage += "结果未完整保存：正文超过 64 KiB，或媒体不是支持的内联格式/超过存储限制；仅保留可安全保存的部分。"
	}
	if match != nil && result.Status == TestRecordStatusSuccess {
		result.shouldDegrade = capture.matchesDegradationCondition(result.ResponseText, match, plan.DegradationOnMismatch)
	}
	// 保留计划选择的模型标识供过滤；仅旧空模型探测记录实际默认模型。
	if result.ModelID == "" && capture.model != "" {
		result.ModelID = capture.model
	}
	return result, nil
}
