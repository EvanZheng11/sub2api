// deepseek-acp 的 pi-ai 提供商只对指定的 sub2api 地址附加当前会话头。
export function apply(ctx, { baseURL }) {
  const target = new URL(baseURL)
  if (!['http:', 'https:'].includes(target.protocol) || target.username || target.password || target.search || target.hash) {
    throw new Error('Expected an HTTP(S) provider base URL without credentials, query or fragment')
  }
  const canonical = (url) => url.href.replace(/\/+$/, '')
  ctx.on('llm-pi-ai/request-headers', (request, headers, next) => {
    if (request.sessionId && request.baseURL && canonical(new URL(request.baseURL)) === canonical(target)) {
      headers.set('X-Session-ID', request.sessionId)
    }
    return next()
  })
}
