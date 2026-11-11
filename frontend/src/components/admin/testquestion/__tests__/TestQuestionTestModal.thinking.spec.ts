import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import TestQuestionTestModal from '../TestQuestionTestModal.vue'

const { listAccounts, listAccountModels, buildTestUrl } = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listAccountModels: vi.fn(),
  buildTestUrl: vi.fn()
}))

vi.mock('@/api/testCenter', () => ({
  testCenterAPI: {
    listAccounts,
    listAccountModels,
    buildTestUrl
  }
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

type StreamChunk = { done: boolean; value?: Uint8Array }

/** 可手动推进的 SSE 流，用来观察「思考过程」在流式过程中的展开状态。 */
function createControllableStream() {
  const encoder = new TextEncoder()
  const buffered: StreamChunk[] = []
  const waiting: Array<(chunk: StreamChunk) => void> = []

  const deliver = (chunk: StreamChunk) => {
    const resolve = waiting.shift()
    if (resolve) resolve(chunk)
    else buffered.push(chunk)
  }

  const read = vi.fn(
    () =>
      new Promise<StreamChunk>((resolve) => {
        const chunk = buffered.shift()
        if (chunk) resolve(chunk)
        else waiting.push(resolve)
      })
  )

  return {
    response: {
      ok: true,
      body: { getReader: () => ({ read }) }
    } as unknown as Response,
    push: (text: string) => deliver({ done: false, value: encoder.encode(text) }),
    end: () => deliver({ done: true })
  }
}

const SelectStub = {
  props: ['modelValue', 'options', 'disabled', 'placeholder', 'valueKey', 'labelKey', 'loading'],
  emits: ['update:modelValue'],
  template: `<select class="select-stub" :data-disabled="disabled ? 'yes' : 'no'">
    <option v-if="placeholder" value="">{{ placeholder }}</option>
    <option v-for="(option, index) in options" :key="index" :value="option.value ?? option.id">{{ option.label ?? option.display_name }}</option>
  </select>`
}

function mountModal() {
  return mount(TestQuestionTestModal, {
    props: {
      show: false,
      question: {
        id: 9,
        title: '基础连通性',
        prompt: '请返回 ok',
        type: 'text',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-02T00:00:00Z'
      }
    } as any,
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Select: SelectStub,
        Icon: true
      }
    }
  })
}

function findSelectWithText(wrapper: ReturnType<typeof mountModal>, text: string) {
  return wrapper.findAll('select.select-stub').find((select) => select.text().includes(text))
}

describe('TestQuestionTestModal 思考过程与尺寸', () => {
  beforeEach(() => {
    listAccounts.mockResolvedValue([
      { id: 21, name: '账号A', platform: 'openai', type: 'oauth', status: 'active' }
    ])
    listAccountModels.mockResolvedValue([{ id: 'gpt-5.4', display_name: 'GPT-5.4' }])
    buildTestUrl.mockImplementation((id: number) => `/api/v1/test-center/accounts/${id}/test`)
    Object.defineProperty(globalThis, 'localStorage', {
      value: {
        getItem: vi.fn((key: string) => (key === 'auth_token' ? 'test-token' : null)),
        setItem: vi.fn(),
        removeItem: vi.fn(),
        clear: vi.fn()
      },
      configurable: true
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('thinking 事件实时展开追加，测试完成后自动收起，且不混入正文', async () => {
    const stream = createControllableStream()
    global.fetch = vi.fn().mockResolvedValue(stream.response) as any

    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    const run = (wrapper.vm as any).startTest()
    await flushPromises()

    stream.push('data: {"type":"thinking","text":"读取题目"}\n')
    await flushPromises()

    expect(wrapper.find('details').exists()).toBe(true)
    expect(wrapper.find('details').attributes('open')).toBeDefined()
    expect(wrapper.find('details').text()).toContain('读取题目')

    stream.push('data: {"type":"thinking","text":"并作答"}\n')
    await flushPromises()
    expect(wrapper.find('details').text()).toContain('读取题目并作答')

    stream.push('data: {"type":"content","text":"ok"}\n')
    stream.push('data: {"type":"test_complete","success":true}\n')
    stream.end()
    await run
    await flushPromises()

    const settled = wrapper.find('details')
    expect(settled.exists()).toBe(true)
    expect(settled.attributes('open')).toBeUndefined()

    const lines = ((wrapper.vm as any).outputLines as Array<{ text: string }>).map((line) => line.text)
    expect(lines.some((text) => text.includes('ok'))).toBe(true)
    expect(lines.some((text) => text.includes('读取题目'))).toBe(false)
  })

  it('没有 thinking 事件时不渲染思考区', async () => {
    const stream = createControllableStream()
    global.fetch = vi.fn().mockResolvedValue(stream.response) as any

    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    const run = (wrapper.vm as any).startTest()
    await flushPromises()

    stream.push('data: {"type":"content","text":"ok"}\n')
    stream.push('data: {"type":"test_complete","success":true}\n')
    stream.end()
    await run
    await flushPromises()

    expect(wrapper.find('details').exists()).toBe(false)
  })

  it('Antigravity 账号同样开放全部七档，不再显示不支持文案', async () => {
    listAccounts.mockResolvedValue([
      { id: 22, name: 'AntiGravity', platform: 'antigravity', type: 'oauth', status: 'active' }
    ])

    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(wrapper.text()).not.toContain('admin.accounts.reasoningEffortUnsupportedHint')
    expect(wrapper.text()).toContain('admin.accounts.reasoningEffortHint')

    const effortSelect = findSelectWithText(wrapper, 'admin.accounts.reasoningEffortDefault')
    expect(effortSelect).toBeTruthy()
    expect(effortSelect!.attributes('data-disabled')).toBe('no')
    expect(effortSelect!.findAll('option').map((option) => option.attributes('value'))).toEqual([
      '',
      'none',
      'minimal',
      'low',
      'medium',
      'high',
      'xhigh',
      'max'
    ])
  })

  it('支持思考强度时仍可选择，且弹框加宽、终端加高', async () => {
    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(wrapper.text()).toContain('admin.accounts.reasoningEffortHint')

    const effortSelect = findSelectWithText(wrapper, 'admin.accounts.reasoningEffortDefault')
    expect(effortSelect).toBeTruthy()
    expect(effortSelect!.attributes('data-disabled')).toBe('no')
    expect(effortSelect!.text()).toContain('high')

    expect(wrapper.find('[width="wide"]').exists()).toBe(true)
    const terminal = wrapper.find('[class*="max-h-[48vh]"]')
    expect(terminal.exists()).toBe(true)
    expect(terminal.classes()).toContain('min-h-[240px]')
  })
})
