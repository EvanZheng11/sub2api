package service

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	credForwardAgentSessionID = "forward_agent_session_id"
	forwardAgentSessionHeader = "X-Session-ID"
	agentMetadataSessionKey   = "forward_agent_metadata_session_id"
)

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
	// 当前聊天/线程优先于可能由父子会话共享的 affinity。只看入站信号，不取出站头、缓存键或请求 ID。
	id := firstAgentSessionHeader(c.Request.Header, "X-OpenCode-Session-Id", "thread-id", claudeCodeSessionHeader)
	if id == "" {
		id = c.GetString(agentMetadataSessionKey)
	}
	if id == "" {
		id = firstAgentSessionHeader(c.Request.Header, explicitOpenAIHeaderSessionNames...)
	}
	if id == "" && isGrokRequestContext(c) {
		id = firstAgentSessionHeader(c.Request.Header, grokConversationIDHeader)
	}
	if id != "" {
		headers.Set(forwardAgentSessionHeader, isolateOpenAISessionID(keyID, id))
	}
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
