import assert from 'node:assert/strict'
import test from 'node:test'
import { apply } from './forward-session.mjs'

test('只向配置的提供商地址发送当前会话标识', () => {
  let hook
  apply({ on(name, fn) { assert.equal(name, 'llm-pi-ai/request-headers'); hook = fn } }, { baseURL: 'https://gateway.example/v1/' })
  for (const [baseURL, sessionId, expected] of [
    ['https://gateway.example/v1', 'a', 'a'],
    ['https://gateway.example/v1/', 'b', 'b'],
    ['https://gateway.example/v1', undefined, null],
    ['https://gateway.example/v10', 'a', null],
    ['https://gateway.example.invalid/v1', 'a', null],
    ['http://gateway.example/v1', 'a', null],
  ]) {
    const headers = new Headers()
    assert.equal(hook({ baseURL, sessionId }, headers, () => 'continued'), 'continued')
    assert.equal(headers.get('X-Session-ID'), expected)
  }
})
