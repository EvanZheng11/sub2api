package service

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const (
	credForwardAgentSessionID = "forward_agent_session_id"
	forwardAgentSessionHeader = "X-Session-ID"
	agentMetadataSessionKey   = "forward_agent_metadata_session_id"
	agentACPSessionKey        = "forward_agent_acp_session_id"
	agentCodexThreadKey       = "forward_agent_codex_thread_id"
	agentPiSessionKey         = "forward_agent_pi_session_id"
)

var acpSessionKeyPattern = regexp.MustCompile(`^ses_[0-9A-Za-z]{26}$`)
var piSessionKeyPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[47][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// 在 Responses 协议转换前保存客户端明确发出的聊天或线程标识。
func rememberResponsesAgentSession(c *gin.Context, body []byte) {
	if c == nil || c.Request == nil {
		return
	}
	ua := c.Request.UserAgent()
	if strings.HasPrefix(ua, "pi/") {
		// Pi Responses 用当前会话 ID 构造 prompt_cache_key。只接收默认 UUID，避免把共享缓存标签当作聊天。
		key := gjson.GetBytes(body, "prompt_cache_key")
		if key.Type == gjson.String && piSessionKeyPattern.MatchString(key.Str) {
			c.Set(agentPiSessionKey, key.Str)
		}
		return
	}
	if openai.IsCodexOfficialClientByHeaders(ua, c.GetHeader("originator")) {
		thread := gjson.GetBytes(body, "client_metadata.thread_id")
		if thread.Type == gjson.String {
			c.Set(agentCodexThreadKey, sanitizeSessionID(thread.Str))
		}
		return
	}
	if !strings.HasPrefix(ua, "opencode/") || !strings.HasSuffix(ua, "/acp") {
		return
	}
	var sessionID string
	key := gjson.GetBytes(body, "prompt_cache_key")
	if key.Type == gjson.String && acpSessionKeyPattern.MatchString(key.Str) &&
		c.GetHeader("X-OpenCode-Parent-Session-Id") == "" && c.GetHeader("X-Parent-Session-Id") == "" {
		sessionID = key.Str
	}
	c.Set(agentACPSessionKey, sessionID)
}

// RememberAgentMetadataSession 只在 Messages 入站时保存原始会话字段，避免把协议转换生成的 ID 当成客户端 ID。
func RememberAgentMetadataSession(c *gin.Context, metadataUserID string) {
	if parsed := ParseMetadataUserID(metadataUserID); parsed != nil {
		if id := sanitizeSessionID(parsed.SessionID); id != "" {
			c.Set(agentMetadataSessionKey, id)
		}
	}
}

func applyForwardAgentSessionID(c *gin.Context, account *Account, headers http.Header) {
	if !account.IsHeaderOverrideEligible() || account.Credentials[credForwardAgentSessionID] != true || headers == nil {
		return
	}
	// 本开关单独管理出站头：保留不了可靠 ID 时也不能发出透传或旧配置留下的原值。
	for key := range headers {
		if strings.EqualFold(key, forwardAgentSessionHeader) {
			delete(headers, key)
		}
	}
	keyID := getAPIKeyIDFromContext(c)
	if keyID <= 0 || c.Request == nil {
		return
	}
	// 当前聊天/线程优先于可能由父子会话共享的 affinity。
	source := "header"
	id := firstAgentSessionHeader(c.Request.Header, "X-OpenCode-Session-Id", "thread-id", claudeCodeSessionHeader, "X-DeepSeek-Harness-Session-Id")
	if id == "" {
		id = c.GetString(agentCodexThreadKey)
		if id != "" {
			source = "codex_thread_body"
		}
	}
	if id == "" {
		id = c.GetString(agentMetadataSessionKey)
		if id != "" {
			source = "messages_metadata"
		}
	}
	if id == "" {
		id = firstAgentSessionHeader(c.Request.Header, explicitOpenAIHeaderSessionNames...)
	}
	if id == "" && isGrokRequestContext(c) {
		id = firstAgentSessionHeader(c.Request.Header, grokConversationIDHeader)
	}
	if id == "" {
		id = c.GetString(agentACPSessionKey)
		source = "opencode_acp_body"
	}
	if id == "" {
		id = c.GetString(agentPiSessionKey)
		source = "pi_responses_body"
	}
	if id != "" {
		headers.Set(forwardAgentSessionHeader, isolateOpenAISessionID(keyID, id))
	} else {
		source = "missing"
	}
	logger.FromContext(c.Request.Context()).Info("gateway.agent_session_forward", zap.Int64("account_id", account.ID), zap.String("source", source))
}

func firstAgentSessionHeader(headers http.Header, names ...string) string {
	for _, name := range names {
		if values := headers.Values(name); len(values) == 1 {
			if id := sanitizeSessionID(values[0]); id != "" {
				return id
			}
		}
	}
	return ""
}
