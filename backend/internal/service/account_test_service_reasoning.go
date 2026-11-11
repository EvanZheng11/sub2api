package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/sjson"
)

// AccountTestRequestError 表示账号测试请求参数不合法（不会发起上游请求）。
// 处理器会把它转换成 HTTP 400，而不是当成已经写入 SSE 的上游错误。
type AccountTestRequestError struct {
	Message string
}

func (e *AccountTestRequestError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// 测试入口只检查标准枚举，不复用正常网关的平台、模型能力限制。
var accountTestReasoningEfforts = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}

// resolveAccountTestReasoningEffort 只归一化并校验枚举，上游是否接受由实际测试返回。
// 空值保持原有探测行为，不增加任何 effort 字段。
func resolveAccountTestReasoningEffort(_ *Account, _, _, raw string) (string, error) {
	effort := strings.ToLower(strings.TrimSpace(raw))
	if effort == "" {
		return "", nil
	}
	for _, option := range accountTestReasoningEfforts {
		if effort == option {
			return effort, nil
		}
	}
	return "", &AccountTestRequestError{Message: fmt.Sprintf(
		"reasoning_effort %q 不是标准枚举；可用值：%s",
		strings.TrimSpace(raw), strings.Join(accountTestReasoningEfforts, ", "),
	)}
}

// firstAccountTestEffort 让内部测试函数保持向后兼容的可变参数调用。
func firstAccountTestEffort(effort []string) string {
	if len(effort) == 0 {
		return ""
	}
	return strings.TrimSpace(effort[0])
}

// setAccountTestAntigravityEffort 在已转换的测试请求上原样覆盖档位，不影响网关转换规则。
func setAccountTestAntigravityEffort(body []byte, effort string) ([]byte, error) {
	return sjson.SetBytes(body, "request.generationConfig.thinkingConfig.thinkingLevel", effort)
}

// accountTestEffortProtocolError 只拒绝没有可验证字段契约的实际路径，不按模型能力拦截。
func accountTestEffortProtocolError(account *Account, modelID, mode string) error {
	if account.IsTypeSafe() {
		return &AccountTestRequestError{Message: "TypeSafe System One 协议暂无可验证的 reasoning_effort 字段契约，无法表达所选档位；未发起上游请求"}
	}
	if account.IsGrok() {
		grokMode := normalizeGrokAccountTestMode(mode)
		model := strings.TrimSpace(modelID)
		if model == "" {
			model = grokDefaultResponsesModel
		}
		model = account.GetMappedModel(model)
		if isMediaAccountTestMode(grokMode) || grokMode == AccountTestModeDefault &&
			(isGrokImageGenerationModel(model) || isGrokVideoGenerationModel(model)) {
			return &AccountTestRequestError{Message: "Grok 原生图片、音视频和 realtime 测试暂无可验证的 effort 字段契约；未发起上游请求"}
		}
	}
	// OpenAI OAuth 的 Responses image tool 可以表达 effort；原生图片端点不臆造字段。
	if account.IsOpenAI() && normalizeAccountTestMode(mode) != AccountTestModeCompact {
		model := modelID
		if model == "" {
			model = openai.DefaultTestModel
		}
		model = account.GetMappedModel(model)
		if isOpenAIImageModel(model) && (account.Type == AccountTypeAPIKey || usesCodexDirectImages(model)) {
			return &AccountTestRequestError{Message: "OpenAI 原生图片测试暂无可验证的 effort 字段契约；未发起上游请求"}
		}
	}
	return nil
}

func isMediaAccountTestMode(mode string) bool {
	switch normalizeGrokAccountTestMode(mode) {
	case AccountTestModeGrokImage, AccountTestModeGrokVideo, AccountTestModeGrokTTS,
		AccountTestModeGrokSTT, AccountTestModeGrokRealtime:
		return true
	default:
		return false
	}
}
