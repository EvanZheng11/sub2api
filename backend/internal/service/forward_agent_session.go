package service

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const (
	credForwardAgentSessionID = "forward_agent_session_id"
	forwardAgentSessionHeader = "X-Session-ID"
	agentMetadataSessionKey   = "forward_agent_metadata_session_id"
	agentACPSessionKey        = "forward_agent_acp_session_id"
)

var acpSessionKeyPattern = regexp.MustCompile(`^ses_[0-9A-Za-z]{26}$`)

// ACP 2.x 的 Responses 请求在部分代理后只保留正文。只接受已知格式的 OpenCode 会话标识。
func rememberOpenCodeACPSession(c *gin.Context, body []byte) {
	if c == nil || c.Request == nil {
		return
	}
	ua := c.Request.UserAgent()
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
	id := firstAgentSessionHeader(c.Request.Header, "X-OpenCode-Session-Id", "thread-id", claudeCodeSessionHeader)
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
