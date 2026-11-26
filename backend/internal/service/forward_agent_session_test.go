package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type sessionRelayTestTransport struct {
	HTTPUpstream
	client *http.Client
}

func (u sessionRelayTestTransport) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(req)
}

func TestForwardAgentSessionAcrossAccountsAndTurns(t *testing.T) {
	received := make(chan []string, 1)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Values(forwardAgentSessionHeader)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(relay.Close)
	svc := openCodeSessionTestService()
	svc.httpUpstream = sessionRelayTestTransport{client: relay.Client()}
	on := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{credForwardAgentSessionID: true}}
	off := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	c := newOpenCodeSessionTestContext(t, "parent-affinity")
	c.Request.Header.Set("X-OpenCode-Session-Id", "chat-A")
	c.Set("api_key", &APIKey{ID: 21})
	send := func(account *Account, body string) string {
		t.Helper()
		resp, err := svc.sendCCUpstreamRequest(context.Background(), c, account, relay.URL+"/v1/chat/completions", []byte(body), false, "token", "", "")
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		ids := <-received
		if len(ids) == 0 {
			return ""
		}
		require.Len(t, ids, 1)
		return ids[0]
	}
	idA := send(on, `{"model":"demo","messages":[]}`)
	require.Equal(t, isolateOpenAISessionID(21, "chat-A"), idA)
	require.Equal(t, idA, send(on, `{"messages":[{"role":"tool","content":"done"}]}`))
	require.Empty(t, send(off, `{}`)) // 同一入站请求换账号
	c.Request.Header.Set("X-OpenCode-Session-Id", "chat-B")
	require.NotEqual(t, idA, send(on, `{}`))
	c.Request.Header.Set("X-OpenCode-Session-Id", "chat-A")
	c.Set("api_key", &APIKey{ID: 22})
	require.NotEqual(t, idA, send(on, `{}`))
	c.Request.Header = make(http.Header)
	c.Request.Header.Set("x-client-request-id", "per-request")
	require.Empty(t, send(on, `{"prompt_cache_key":"shared","previous_response_id":"resp_x"}`))
}

func TestForwardAgentSessionAcrossResponsesBuilders(t *testing.T) {
	svc := openCodeSessionTestService()
	account := openCodeSessionTestAccount("https://relay.example.com/v1")
	account.Credentials[credForwardAgentSessionID] = true
	body := []byte(`{"model":"demo","input":"hello"}`)
	for _, passthrough := range []bool{false, true} {
		for _, tt := range []struct{ header, value, metadata, want string }{
			{"thread-id", "thread", "", "thread"},
			{"session-id", "codex", "", "codex"},
			{"X-Claude-Code-Session-Id", "claude", "", "claude"},
			{"", "", `{"device_id":"private-device","session_id":"claude"}`, "claude"},
			{"X-Session-ID", "pi", "", "pi"},
			{"X-Session-Affinity", "pi-shared", "", "pi-shared"},
			{"X-Conversation-ID", "other-tool", "", "other-tool"},
			{"session_id", "sdk", "", "sdk"},
			{"session_id", "invalid\nvalue", "", ""},
			{"x-client-request-id", "per-request", "", ""},
		} {
			c := newOpenCodeSessionTestContext(t, "")
			c.Set("api_key", &APIKey{ID: 12})
			if tt.header != "" {
				c.Request.Header.Set(tt.header, tt.value)
			}
			RememberAgentMetadataSession(c, tt.metadata)
			var req *http.Request
			var err error
			if passthrough {
				req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, account, body, "token")
			} else {
				req, err = svc.buildUpstreamRequest(context.Background(), c, account, body, "token", false, "", false)
			}
			require.NoError(t, err)
			require.Equal(t, isolateOpenAISessionID(12, tt.want), req.Header.Get(forwardAgentSessionHeader), "header=%s passthrough=%t", tt.header, passthrough)
		}
	}
}

func TestForwardAgentSessionConfig(t *testing.T) {
	creds := map[string]any{credForwardAgentSessionID: true, credKeyHeaderOverrides: map[string]string{"X-Session-ID": "fixed"}}
	require.NoError(t, NormalizeHeaderOverrideCredentials(creds))
	creds[credKeyHeaderOverrideEnabled] = true
	require.ErrorContains(t, NormalizeHeaderOverrideCredentials(creds), "X-Session-ID")
	creds[credForwardAgentSessionID] = false
	require.NoError(t, NormalizeHeaderOverrideCredentials(creds))
	creds[credForwardAgentSessionID] = "false"
	require.ErrorContains(t, NormalizeHeaderOverrideCredentials(creds), "boolean")
}
