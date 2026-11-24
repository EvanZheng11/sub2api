package admin

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/util/logredact"
	"github.com/gin-gonic/gin"
)

// ScheduledTestHandler handles admin scheduled-test-plan management.
type ScheduledTestHandler struct {
	scheduledTestSvc *service.ScheduledTestService
	runner           *service.ScheduledTestRunnerService
}

// NewScheduledTestHandler creates a new ScheduledTestHandler.
func NewScheduledTestHandler(scheduledTestSvc *service.ScheduledTestService, runner *service.ScheduledTestRunnerService) *ScheduledTestHandler {
	return &ScheduledTestHandler{scheduledTestSvc: scheduledTestSvc, runner: runner}
}

// RunNow 只接受已保存的计划 ID，不接收临时配置覆盖。
func (h *ScheduledTestHandler) RunNow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid plan id")
		return
	}
	run, err := h.runner.RunNow(c.Request.Context(), id)
	switch {
	case err == nil:
		c.JSON(http.StatusAccepted, run)
	case errors.Is(err, service.ErrScheduledTestPlanNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, service.ErrScheduledTestRunConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrScheduledTestRunBusy):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		response.InternalError(c, "无法启动测试")
	}
}

func (h *ScheduledTestHandler) GetRun(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid plan id")
		return
	}
	run, err := h.runner.GetRun(id, c.Param("run_id"))
	if err != nil {
		response.NotFound(c, "运行记录不存在或已过期")
		return
	}
	c.JSON(http.StatusOK, run)
}

type createScheduledTestPlanRequest struct {
	TestQuestionID        *int64          `json:"test_question_id"`
	ReasoningEffort       string          `json:"reasoning_effort"`
	AccountID             int64           `json:"account_id" binding:"required"`
	ModelID               string          `json:"model_id"`
	CronExpression        string          `json:"cron_expression" binding:"required"`
	Enabled               *bool           `json:"enabled"`
	MaxResults            int             `json:"max_results"`
	AutoRecover           *bool           `json:"auto_recover"`
	DegradationEnabled    bool            `json:"degradation_enabled"`
	DegradationMatchText  string          `json:"degradation_match_text"`
	DegradationMatchMode  json.RawMessage `json:"degradation_match_mode"`
	DegradationOnMismatch bool            `json:"degradation_on_mismatch"`
}

type updateScheduledTestPlanRequest struct {
	TestQuestionID        *int64          `json:"test_question_id"`
	ReasoningEffort       *string         `json:"reasoning_effort"`
	ModelID               string          `json:"model_id"`
	CronExpression        string          `json:"cron_expression"`
	Enabled               *bool           `json:"enabled"`
	MaxResults            int             `json:"max_results"`
	AutoRecover           *bool           `json:"auto_recover"`
	DegradationEnabled    *bool           `json:"degradation_enabled"`
	DegradationMatchText  *string         `json:"degradation_match_text"`
	DegradationMatchMode  json.RawMessage `json:"degradation_match_mode"`
	DegradationOnMismatch *bool           `json:"degradation_on_mismatch"`
}

// List 供管理员查询计划及降级配置，可按题库 ID 筛选。
func (h *ScheduledTestHandler) List(c *gin.Context) {
	h.list(c, true)
}

func (h *ScheduledTestHandler) ListReadonly(c *gin.Context) {
	h.list(c, false)
}

func (h *ScheduledTestHandler) list(c *gin.Context, includeDegradation bool) {
	var questionID *int64
	if raw, present := c.GetQuery("test_question_id"); present {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "invalid test_question_id")
			return
		}
		questionID = &id
	}
	plans, err := h.scheduledTestSvc.ListPlans(c.Request.Context(), questionID)
	if err != nil {
		log.Printf("[定时测试] 查询计划失败: %s", logredact.RedactText(err.Error(), "api_key", "authorization"))
		response.InternalError(c, "查询定时测试计划失败")
		return
	}
	if plans == nil {
		plans = []*service.ScheduledTestPlan{}
	}
	if includeDegradation {
		c.JSON(http.StatusOK, plans)
		return
	}
	// 同名外层字段遮蔽管理配置，保留普通用户列表原有的 JSON 合约。
	type readonlyPlan struct {
		*service.ScheduledTestPlan
		DegradationEnabled    *bool   `json:"degradation_enabled,omitempty"`
		DegradationMatchText  *string `json:"degradation_match_text,omitempty"`
		DegradationMatchMode  *string `json:"degradation_match_mode,omitempty"`
		DegradationOnMismatch *bool   `json:"degradation_on_mismatch,omitempty"`
	}
	items := make([]readonlyPlan, 0, len(plans))
	for _, plan := range plans {
		items = append(items, readonlyPlan{ScheduledTestPlan: plan})
	}
	c.JSON(http.StatusOK, items)
}

// ListByAccount GET /admin/accounts/:id/scheduled-test-plans
func (h *ScheduledTestHandler) ListByAccount(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid account id")
		return
	}

	plans, err := h.scheduledTestSvc.ListPlansByAccount(c.Request.Context(), accountID)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, plans)
}

// Create POST /admin/scheduled-test-plans
func (h *ScheduledTestHandler) Create(c *gin.Context) {
	var req createScheduledTestPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	plan := &service.ScheduledTestPlan{
		TestQuestionID:        req.TestQuestionID,
		ReasoningEffort:       req.ReasoningEffort,
		AccountID:             req.AccountID,
		ModelID:               req.ModelID,
		CronExpression:        req.CronExpression,
		Enabled:               true,
		MaxResults:            req.MaxResults,
		DegradationEnabled:    req.DegradationEnabled,
		DegradationMatchText:  req.DegradationMatchText,
		DegradationOnMismatch: req.DegradationOnMismatch,
	}
	if !applyScheduledTestMatchMode(c, plan, req.DegradationMatchMode) {
		return
	}
	if req.Enabled != nil {
		plan.Enabled = *req.Enabled
	}
	if req.AutoRecover != nil {
		plan.AutoRecover = *req.AutoRecover
	}

	created, err := h.scheduledTestSvc.CreatePlan(c.Request.Context(), plan)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, created)
}

// Update PUT /admin/scheduled-test-plans/:id
func (h *ScheduledTestHandler) Update(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid plan id")
		return
	}

	existing, err := h.scheduledTestSvc.GetPlan(c.Request.Context(), planID)
	if err != nil {
		response.NotFound(c, "plan not found")
		return
	}

	var req updateScheduledTestPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.TestQuestionID != nil {
		existing.TestQuestionID = req.TestQuestionID
	}
	if req.ReasoningEffort != nil {
		existing.ReasoningEffort = *req.ReasoningEffort
	}
	if req.MaxResults < 0 || req.MaxResults > 1000 {
		response.BadRequest(c, "invalid max_results")
		return
	}
	if req.ModelID != "" {
		existing.ModelID = req.ModelID
	}
	if req.CronExpression != "" {
		existing.CronExpression = req.CronExpression
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.MaxResults > 0 {
		existing.MaxResults = req.MaxResults
	}
	if req.AutoRecover != nil {
		existing.AutoRecover = *req.AutoRecover
	}
	if req.DegradationEnabled != nil {
		existing.DegradationEnabled = *req.DegradationEnabled
	}
	if req.DegradationMatchText != nil {
		existing.DegradationMatchText = *req.DegradationMatchText
	}
	if req.DegradationOnMismatch != nil {
		existing.DegradationOnMismatch = *req.DegradationOnMismatch
	}
	if !applyScheduledTestMatchMode(c, existing, req.DegradationMatchMode) {
		return
	}

	updated, err := h.scheduledTestSvc.UpdatePlan(c.Request.Context(), existing)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, updated)
}

func applyScheduledTestMatchMode(c *gin.Context, plan *service.ScheduledTestPlan, raw json.RawMessage) bool {
	if raw == nil {
		return true
	}
	var mode string
	if err := json.Unmarshal(raw, &mode); err != nil || mode == "" {
		response.BadRequest(c, "degradation_match_mode 仅支持 contains 或 regex")
		return false
	}
	plan.DegradationMatchMode = mode
	return true
}

// Delete DELETE /admin/scheduled-test-plans/:id
func (h *ScheduledTestHandler) Delete(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid plan id")
		return
	}

	if err := h.scheduledTestSvc.DeletePlan(c.Request.Context(), planID); err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// ListResults 供管理员及登录用户只读查询计划结果。
func (h *ScheduledTestHandler) ListResults(c *gin.Context) {
	planID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || planID <= 0 {
		response.BadRequest(c, "invalid plan id")
		return
	}

	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 {
		limit = l
	}
	// 结果可能包含内联媒体，限制单次查询数量，不能由调用方无限放大。
	if limit > 100 {
		limit = 100
	}

	results, err := h.scheduledTestSvc.ListResults(c.Request.Context(), planID, limit)
	if err != nil {
		log.Printf("[定时测试] 查询结果失败 plan=%d: %s", planID, logredact.RedactText(err.Error(), "api_key", "authorization"))
		response.InternalError(c, "查询定时测试结果失败")
		return
	}
	if results == nil {
		results = []*service.ScheduledTestResult{}
	}
	c.JSON(http.StatusOK, results)
}
