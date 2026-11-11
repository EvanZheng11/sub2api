//go:build unit

package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func sseData(payload string) string {
	return "data: " + payload + "\n\n"
}

func assertThinkingSeparated(t *testing.T, body, thinking, content string) {
	t.Helper()
	responseText, errMsg := parseTestSSEOutput(body)
	require.Empty(t, errMsg)
	require.Equal(t, content, responseText)
	require.Contains(t, body, `"type":"thinking"`)
	require.Contains(t, body, thinking)
	require.NotContains(t, responseText, thinking)
}

func TestProcessClaudeStream_EmitsThinkingDeltaSeparately(t *testing.T) {
	ctx, recorder := newTestContext()
	svc := &AccountTestService{}
	stream := strings.NewReader(
		sseData(`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"先想"}}`) +
			sseData(`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":""}}`) +
			sseData(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"正文"}}`) +
			sseData(`{"type":"message_stop"}`),
	)

	require.NoError(t, svc.processClaudeStream(ctx, stream))

	body := recorder.Body.String()
	assertThinkingSeparated(t, body, "先想", "正文")
	require.Equal(t, 1, strings.Count(body, `"type":"thinking"`))
	require.NotContains(t, body, `"text":"先想","type":"content"`)
	require.Contains(t, body, `"type":"content"`)
	require.Contains(t, body, `"text":"正文"`)
}

func TestProcessOpenAIChatCompletionsStream_EmitsReasoningContent(t *testing.T) {
	ctx, recorder := newTestContext()
	svc := &AccountTestService{}
	stream := strings.NewReader(
		sseData(`{"choices":[{"delta":{"reasoning_content":"推理","content":""}}]}`) +
			sseData(`{"choices":[{"delta":{"reasoning_content":"","content":"答案"}}]}`) +
			sseData(`{"choices":[{"delta":{"reasoning_content":{"text":"对象不算"}},"message":{"reasoning_content":"整段思考","content":"补充"}}]}`) +
			sseData(`[DONE]`),
	)

	require.NoError(t, svc.processOpenAIChatCompletionsStream(ctx, stream))

	body := recorder.Body.String()
	assertThinkingSeparated(t, body, "推理", "答案补充")
	require.Contains(t, body, `"text":"整段思考"`)
	require.NotContains(t, body, "对象不算")
	require.Equal(t, 2, strings.Count(body, `"type":"thinking"`))
}

func TestProcessOpenAIStream_EmitsReasoningDeltas(t *testing.T) {
	ctx, recorder := newTestContext()
	svc := &AccountTestService{}
	stream := strings.NewReader(
		sseData(`{"type":"response.reasoning_text.delta","delta":"思考一"}`) +
			sseData(`{"type":"response.reasoning_text.delta","delta":""}`) +
			sseData(`{"type":"response.reasoning_summary_text.delta","delta":"摘要"}`) +
			sseData(`{"type":"response.output_text.delta","delta":"可见正文"}`) +
			sseData(`{"type":"response.completed"}`),
	)

	require.NoError(t, svc.processOpenAIStream(ctx, stream))

	body := recorder.Body.String()
	assertThinkingSeparated(t, body, "思考一", "可见正文")
	require.Contains(t, body, `"text":"摘要"`)
	require.Equal(t, 2, strings.Count(body, `"type":"thinking"`))
	require.Contains(t, body, `"type":"content"`)
}

func TestProcessGeminiStream_ThoughtPartIsThinkingNotContent(t *testing.T) {
	ctx, recorder := newTestContext()
	svc := &AccountTestService{}
	stream := strings.NewReader(
		sseData(`{"candidates":[{"content":{"parts":[{"text":"内心","thought":true},{"text":"回答"},{"text":"仍是正文","thought":"true"},{"text":"签名旁白","thoughtSignature":"sig"}]}}]}`) +
			sseData(`[DONE]`),
	)

	require.NoError(t, svc.processGeminiStream(ctx, stream))

	body := recorder.Body.String()
	responseText, errMsg := parseTestSSEOutput(body)
	require.Empty(t, errMsg)
	require.Equal(t, "回答仍是正文签名旁白", responseText)
	require.Contains(t, body, `"type":"thinking"`)
	require.Contains(t, body, `"text":"内心"`)
	require.Equal(t, 1, strings.Count(body, `"type":"thinking"`))
	require.NotContains(t, responseText, "内心")
}

func TestProcessCNProviderAdaptiveAnthropicStream_EmitsThinkingDelta(t *testing.T) {
	ctx, recorder := newTestContext()
	svc := &AccountTestService{}
	stream := strings.NewReader(
		sseData(`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"适配思考"}}`) +
			sseData(`{"type":"content_block_delta","delta":{"type":"text_delta","text":""}}`) +
			sseData(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"适配正文"}}`) +
			sseData(`{"type":"message_stop"}`),
	)

	require.NoError(t, svc.processCNProviderAdaptiveAnthropicStream(ctx, stream))

	body := recorder.Body.String()
	assertThinkingSeparated(t, body, "适配思考", "适配正文")
	require.Equal(t, 1, strings.Count(body, `"type":"thinking"`))
	require.NotContains(t, body, `"text":""`)
}

func TestParseTestSSEOutput_IgnoresThinking(t *testing.T) {
	body := "" +
		sseData(`{"type":"thinking","text":"不要进历史"}`) +
		sseData(`{"type":"content","text":"甲"}`) +
		sseData(`{"type":"thinking","text":"第二次思考"}`) +
		sseData(`{"type":"content","text":"乙"}`) +
		sseData(`{"type":"error","error":"上游失败"}`)

	responseText, errMsg := parseTestSSEOutput(body)
	require.Equal(t, "甲乙", responseText)
	require.Equal(t, "上游失败", errMsg)
	require.NotContains(t, responseText, "不要进历史")
	require.NotContains(t, responseText, "第二次思考")
}

func TestAccountTestRecorder_IgnoresThinking(t *testing.T) {
	recorder := newTestRecorder()
	recorder.capture(TestEvent{Type: "thinking", Text: "实时思考"})
	recorder.capture(TestEvent{Type: "content", Text: "只要正文"})
	recorder.capture(TestEvent{Type: "thinking", Text: "收尾思考"})
	recorder.capture(TestEvent{Type: "test_complete", Success: true})

	input, media := recorder.finish(recorder.input.StartedAt)
	require.Equal(t, "只要正文", input.ResponseText)
	require.NotContains(t, input.ResponseText, "实时思考")
	require.NotContains(t, input.ResponseText, "收尾思考")
	require.Empty(t, media)
}
