//go:build unit

package service

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 捕获最终请求，确认媒体路径不在本地拦截、不丢档位、不删参重试。
func TestAccountTestMediaEffortPassesToUpstream(t *testing.T) {
	for _, tc := range []struct {
		name, model, mode, field string
		oauth, grok              bool
	}{
		{name: "openai-image", model: "gpt-image-1", field: "reasoning_effort"},
		{name: "openai-direct", model: "gpt-image-2", oauth: true, field: "reasoning_effort"},
		{name: "openai-responses", model: "gpt-image-1", oauth: true, field: "reasoning.effort"},
		{name: "grok-image", model: "grok-imagine-image", grok: true, field: "reasoning_effort"},
		{name: "grok-image-edit", model: "grok-imagine-image", mode: AccountTestModeGrokImage, grok: true, field: "reasoning_effort"},
		{name: "grok-video", model: "grok-imagine-video", grok: true, field: "reasoning_effort"},
		{name: "grok-tts", mode: AccountTestModeGrokTTS, grok: true, field: "reasoning_effort"},
		{name: "grok-stt", mode: AccountTestModeGrokSTT, grok: true, field: "multipart"},
	} {
		for _, effort := range append([]string{""}, accountTestReasoningEfforts...) {
			t.Run(tc.name+"/"+effort, func(t *testing.T) {
				account := reasoningTestOpenAIAccount()
				if tc.grok {
					account = reasoningTestGrokAccount()
				}
				if tc.oauth {
					account.Type = AccountTypeOAuth
					account.Credentials["access_token"] = "test-token"
				}
				upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"effort rejected"}}`)}
				wantRequests := 1
				if tc.name == "grok-tts" && effort == "" {
					// 默认不改原有 TTS 参数探测行为。
					wantRequests = 3
					for i := 0; i < wantRequests; i++ {
						upstream.responses = append(upstream.responses, newJSONResponse(400, `{"error":{"message":"effort rejected"}}`))
					}
				}
				svc := reasoningTestService(account, upstream)
				c, rec := newTestContext()
				opts := AccountTestOptions{ReasoningEffort: effort}
				if tc.name == "grok-image-edit" {
					opts.ImageDataURL = "data:image/png;base64,aGVsbG8="
				}
				err := svc.TestAccountConnection(c, account.ID, tc.model, "", tc.mode, opts)
				require.ErrorContains(t, err, "effort rejected")
				require.Len(t, upstream.requests, wantRequests)
				require.Contains(t, rec.Body.String(), "effort rejected")
				if tc.field != "multipart" {
					value := gjson.GetBytes(upstream.lastBody, tc.field)
					require.Equal(t, effort != "", value.Exists(), string(upstream.lastBody))
					require.Equal(t, effort, value.String())
					return
				}
				_, params, err := mime.ParseMediaType(upstream.lastReq.Header.Get("Content-Type"))
				require.NoError(t, err)
				reader := multipart.NewReader(bytes.NewReader(upstream.lastBody), params["boundary"])
				fields := map[string]string{}
				for {
					part, err := reader.NextPart()
					if err == io.EOF {
						break
					}
					require.NoError(t, err)
					data, err := io.ReadAll(part)
					require.NoError(t, err)
					fields[part.FormName()] = string(data)
				}
				value, exists := fields["reasoning_effort"]
				require.Equal(t, effort != "", exists)
				require.Equal(t, effort, value)
			})
		}
	}
}
