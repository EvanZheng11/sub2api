//go:build unit

package service

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAccountTestForceEffortStandardEnums(t *testing.T) {
	for _, platform := range []string{PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformGrok, PlatformAntigravity, PlatformTypeSafe, PlatformDeepseek, PlatformOpenCodeGo} {
		for _, effort := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", ""} {
			got, err := resolveAccountTestReasoningEffort(&Account{Platform: platform}, "unknown-model", AccountTestModeCompact, " "+strings.ToUpper(effort)+" ")
			require.NoError(t, err, platform)
			require.Equal(t, effort, got)
		}
	}
	_, err := resolveAccountTestReasoningEffort(nil, "", "", "ultra")
	require.ErrorContains(t, err, "不是标准枚举")
}

func TestAccountTestForceEffortTypeSafeRejectsBeforeUpstream(t *testing.T) {
	for _, effort := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"} {
		svc, _, requests, c, rec := newTypeSafeAccountTestFixture(t, 200, `{}`)
		err := svc.TestAccountConnection(c, 31, "", "hello", "", AccountTestOptions{ReasoningEffort: effort})
		var reqErr *AccountTestRequestError
		require.ErrorAs(t, err, &reqErr)
		require.Contains(t, err.Error(), "无法表达所选档位")
		require.Empty(t, *requests)
		require.Empty(t, rec.Body.String())
	}
}

func TestAccountTestForceEffortAntigravityOAuth(t *testing.T) {
	for _, model := range []string{"claude-sonnet-4-6", "gemini-2.5-flash", "gemini-3.1-flash-image"} {
		for _, effort := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", ""} {
			t.Run(model+"/"+effort, func(t *testing.T) {
				account := antigravityPromptTestAccount()
				// 固定映射使测试只关注所选档位，不依赖默认白名单变动。
				account.Credentials["model_mapping"] = map[string]any{model: model}
				upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"unsupported thinkingLevel"}}`)}
				svc := antigravityPromptTestService(account, upstream)
				c, rec := newTestContext()
				err := svc.TestAccountConnection(c, account.ID, model, "hello", "", AccountTestOptions{ReasoningEffort: effort})
				require.ErrorContains(t, err, "unsupported thinkingLevel")
				require.Len(t, upstream.requests, 1, "上游 400 不能删除参数重试")
				value := gjson.GetBytes(upstream.lastBody, "request.generationConfig.thinkingConfig.thinkingLevel")
				require.Equal(t, effort, value.String())
				require.Equal(t, effort != "", value.Exists())
				require.Contains(t, rec.Body.String(), "unsupported thinkingLevel")
			})
		}
	}
}

func TestAccountTestForceEffortBedrockAndCompact(t *testing.T) {
	for _, path := range []string{"bedrock", "compact"} {
		for _, effort := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", ""} {
			t.Run(path+"/"+effort, func(t *testing.T) {
				account := reasoningTestOpenAIAccount()
				model, mode, field := "gpt-5.4", AccountTestModeCompact, "reasoning.effort"
				if path == "bedrock" {
					account = reasoningTestClaudeAccount()
					account.Type = AccountTypeBedrock
					account.Credentials["auth_mode"] = "apikey"
					account.Credentials["aws_region"] = "us-east-1"
					model, mode, field = "claude-sonnet-4-6", "", "output_config.effort"
				}
				upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"unsupported effort"}}`)}
				svc := reasoningTestService(account, upstream)
				c, _ := newTestContext()
				err := svc.TestAccountConnection(c, account.ID, model, "", mode, AccountTestOptions{ReasoningEffort: effort})
				require.ErrorContains(t, err, "unsupported effort")
				require.Len(t, upstream.requests, 1)
				require.Equal(t, effort, gjson.GetBytes(upstream.lastBody, field).String())
				require.Equal(t, effort != "", gjson.GetBytes(upstream.lastBody, field).Exists())
			})
		}
	}
}

func TestAccountTestForceEffortAdaptiveCNProtocols(t *testing.T) {
	for _, effort := range []string{"max", ""} {
		account := adaptiveCNAccountTestAccount(9401, PlatformDeepseek)
		svc, upstream := adaptiveCNAccountTestService(account, adaptiveCNChatTestResponse(), adaptiveCNAnthropicTestResponse(), adaptiveCNResponsesTestResponse())
		c, _ := newTestContext()
		require.NoError(t, svc.TestAccountConnection(c, account.ID, "deepseek-chat", "hello", "", AccountTestOptions{ReasoningEffort: effort}))
		require.Len(t, upstream.requests, 3)
		for i, field := range []string{"reasoning_effort", "output_config.effort", "reasoning.effort"} {
			require.Equal(t, effort, gjson.GetBytes(upstream.bodies[i], field).String())
			require.Equal(t, effort != "", gjson.GetBytes(upstream.bodies[i], field).Exists())
		}
	}
}

func TestAccountTestForceEffortPinnedAndModelRoutedProtocols(t *testing.T) {
	for _, platform := range []string{PlatformDeepseek, PlatformOpenCodeGo} {
		for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolAnthropic, APIProtocolResponses} {
			for _, effort := range []string{"max", ""} {
				account := adaptiveCNAccountTestAccount(9402, platform)
				if platform == PlatformOpenCodeGo {
					account = openCodeGoTestAccount(9402)
				}
				account.Credentials["api_protocol"] = protocol
				response, field := adaptiveCNChatTestResponse(), "reasoning_effort"
				if protocol == APIProtocolAnthropic {
					response, field = adaptiveCNAnthropicTestResponse(), "output_config.effort"
				}
				if protocol == APIProtocolResponses {
					response, field = adaptiveCNResponsesTestResponse(), "reasoning.effort"
				}
				svc, upstream := adaptiveCNAccountTestService(account, response)
				c, _ := newTestContext()
				require.NoError(t, svc.TestAccountConnection(c, account.ID, "deepseek-chat", "hello", "", AccountTestOptions{ReasoningEffort: effort}))
				require.Len(t, upstream.requests, 1)
				require.Equal(t, effort, gjson.GetBytes(upstream.lastBody, field).String(), platform+protocol)
				require.Equal(t, effort != "", gjson.GetBytes(upstream.lastBody, field).Exists())
			}
		}
	}
}

func TestAccountTestForceEffortModelRoutedAdaptive(t *testing.T) {
	for _, tc := range []struct{ model, field string }{
		{"deepseek-v4-flash", "reasoning_effort"},
		{"minimax-m3", "output_config.effort"},
		{"grok-4.6", "reasoning.effort"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			account := openCodeGoTestAccount(9403)
			upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"unsupported effort"}}`)}
			svc := reasoningTestService(account, upstream)
			c, _ := newTestContext()
			require.ErrorContains(t, svc.TestAccountConnection(c, account.ID, tc.model, "hello", "", AccountTestOptions{ReasoningEffort: "max"}), "unsupported effort")
			require.Len(t, upstream.requests, 1)
			require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, tc.field).String())
		})
	}
}

func TestAccountTestForceEffortMediaRejectsBeforeUpstream(t *testing.T) {
	for _, tc := range []struct{ platform, kind, model, mode string }{
		{PlatformGrok, AccountTypeAPIKey, "grok-4.5", AccountTestModeGrokImage},
		{PlatformGrok, AccountTypeAPIKey, "grok-4.5", AccountTestModeGrokVideo},
		{PlatformGrok, AccountTypeAPIKey, "grok-4.5", AccountTestModeGrokTTS},
		{PlatformGrok, AccountTypeAPIKey, "grok-4.5", AccountTestModeGrokSTT},
		{PlatformGrok, AccountTypeAPIKey, "grok-4.5", AccountTestModeGrokRealtime},
		{PlatformGrok, AccountTypeAPIKey, "alias", ""},
		{PlatformOpenAI, AccountTypeAPIKey, "gpt-image-1", ""},
		{PlatformOpenAI, AccountTypeOAuth, "gpt-image-2", ""},
	} {
		t.Run(tc.platform+tc.kind+tc.model+tc.mode, func(t *testing.T) {
			account := reasoningTestOpenAIAccount()
			account.Platform, account.Type = tc.platform, tc.kind
			account.Credentials["model_mapping"] = map[string]any{"alias": "grok-imagine-video"}
			upstream := &httpUpstreamRecorder{}
			svc := reasoningTestService(account, upstream)
			c, rec := newTestContext()
			err := svc.TestAccountConnection(c, account.ID, tc.model, "", tc.mode, AccountTestOptions{ReasoningEffort: "high"})
			var reqErr *AccountTestRequestError
			require.ErrorAs(t, err, &reqErr)
			require.Contains(t, err.Error(), "未发起上游请求")
			require.Nil(t, upstream.lastReq)
			require.Empty(t, rec.Body.String())
		})
	}
}

func TestAccountTestForceEffortGrokTextOverridesMediaAndSearch(t *testing.T) {
	for _, mode := range []string{AccountTestModeGrokText, AccountTestModeGrokSearch} {
		account := reasoningTestGrokAccount()
		upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"unsupported effort"}}`)}
		svc := reasoningTestService(account, upstream)
		c, _ := newTestContext()
		require.ErrorContains(t, svc.TestAccountConnection(c, account.ID, "grok-imagine-image", "hello", mode, AccountTestOptions{ReasoningEffort: "max"}), "unsupported effort")
		require.Len(t, upstream.requests, 1)
		require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
	}
}

func TestAccountTestForceEffortOpenAIImageResponses(t *testing.T) {
	account := reasoningTestOpenAIAccount()
	account.Type = AccountTypeOAuth
	account.Credentials["access_token"] = "test-token"
	upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusBadRequest, `{"error":{"message":"unsupported effort"}}`)}
	svc := reasoningTestService(account, upstream)
	c, _ := newTestContext()
	require.ErrorContains(t, svc.TestAccountConnection(c, account.ID, "gpt-image-1", "draw a cat", "", AccountTestOptions{ReasoningEffort: "max"}), "unsupported effort")
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
}

func TestAccountTestForceEffortGeminiAndAntigravityAPIKey(t *testing.T) {
	for _, platform := range []string{PlatformGemini, PlatformAntigravity} {
		for _, model := range []string{"gemini-2.5-flash", "gemini-3.1-flash-image"} {
			for _, effort := range []string{"max", ""} {
				account := reasoningTestOpenAIAccount()
				account.Platform = platform
				upstream := &httpUpstreamRecorder{resp: newJSONResponse(400, `{"error":{"message":"unsupported thinkingLevel"}}`)}
				svc := reasoningTestService(account, upstream)
				c, _ := newTestContext()
				require.ErrorContains(t, svc.TestAccountConnection(c, account.ID, model, "hello", "", AccountTestOptions{ReasoningEffort: effort}), "unsupported thinkingLevel")
				require.Len(t, upstream.requests, 1)
				field := gjson.GetBytes(upstream.lastBody, "generationConfig.thinkingConfig.thinkingLevel")
				require.Equal(t, effort, field.String())
				require.Equal(t, effort != "", field.Exists())
			}
		}
	}
}
