//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// 在真实的协议转换出口验收：模拟供应端只读最终到达的请求头。
func TestForwardAgentClientsToChatSupplier(t *testing.T) {
	seen := make(chan []string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Values(forwardAgentSessionHeader)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"chatcmpl_demo","object":"chat.completion","model":"demo","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	t.Cleanup(upstream.Close)
	for _, tc := range []struct {
		client, ua, header string
		messages           bool
	}{
		{"dsh ACP adapter", "deepseek-harness/0.2.2-rc.5", "X-Session-ID", true},
		{"dsh native", "deepseek-harness/0.2.2-rc.5", "X-DeepSeek-Harness-Session-Id", false},
		{"OpenCode ACP", "opencode/latest/2.4.1/acp", "X-OpenCode-Session-Id", false},
		{"Codex", "codex_exec/0.169.0", "thread-id", false},
		{"Codex body only", "codex_exec/0.169.0", "", false},
		{"Pi Messages", "pi/1.4.0", "X-Session-Affinity", true},
		{"Pi Responses", "pi/1.4.0", "session-id", false},
		{"other", "custom-sdk", "X-Conversation-ID", false},
	} {
		t.Run(tc.client, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: sessionRelayTestTransport{client: upstream.Client()}}
			a := forceChatResponsesFallbackAccount()
			a.Credentials["base_url"] = upstream.URL
			for _, turn := range []struct {
				id  string
				key int64
				on  bool
			}{{"session-A", 1, true}, {"session-A", 1, true}, {"session-B", 1, true}, {"session-A", 2, true}, {"session-A", 1, false}} {
				a.Credentials[credForwardAgentSessionID] = turn.on
				c := newOpenCodeSessionTestContext(t, "")
				c.Set("api_key", &APIKey{ID: turn.key})
				c.Request.Header.Set("User-Agent", tc.ua)
				data := map[string]any{"model": "demo", "input": "hello"}
				if tc.header != "" {
					c.Request.Header.Set(tc.header, turn.id)
				} else {
					data["client_metadata"] = map[string]string{"thread_id": turn.id}
				}
				var err error
				if tc.messages {
					c.Request.URL.Path = "/v1/messages"
					_, err = svc.ForwardAsAnthropic(context.Background(), c, a, []byte(`{"model":"demo","messages":[{"role":"user","content":"hello"}],"max_tokens":32,"output_config":{"effort":"high"}}`), "", "")
				} else {
					body, e := json.Marshal(data)
					require.NoError(t, e)
					_, err = svc.Forward(context.Background(), c, a, body)
				}
				require.NoError(t, err)
				ids := <-seen
				if turn.on {
					require.Equal(t, []string{isolateOpenAISessionID(turn.key, turn.id)}, ids)
				} else {
					require.Empty(t, ids)
				}
			}
		})
	}
}
