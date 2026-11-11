import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AccountTestModal from '../AccountTestModal.vue'

const { getAvailableModels, listTestQuestions, copyToClipboard } = vi.hoisted(() => ({
  getAvailableModels: vi.fn(),
  listTestQuestions: vi.fn(),
  copyToClipboard: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: { getAvailableModels },
    testQuestions: { list: listTestQuestions }
  }
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard })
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

function mountModal(account: Record<string, unknown>) {
  return mount(AccountTestModal, {
    props: { show: false, account } as any,
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Select: SelectStub,
        TextArea: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template:
            '<textarea class="textarea-stub" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        },
        Icon: true
      }
    }
  })
}

function findSelectWithText(wrapper: ReturnType<typeof mountModal>, text: string) {
  return wrapper.findAll('select.select-stub').find((select) => select.text().includes(text))
}

describe('AccountTestModal 思考过程与尺寸', () => {
  beforeEach(() => {
    getAvailableModels.mockResolvedValue([{ id: 'gpt-5.4', display_name: 'GPT-5.4' }])
    listTestQuestions.mockResolvedValue([])
    copyToClipboard.mockReset()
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

  it('thinking 事件实时展开追加，测试完成后自动收起，且不进入正文与复制内容', async () => {
    const stream = createControllableStream()
    global.fetch = vi.fn().mockResolvedValue(stream.response) as any

    const wrapper = mountModal({
      id: 7,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    const run = (wrapper.vm as any).startTest()
    await flushPromises()

    stream.push('data: {"type":"thinking","text":"先分析题目"}\n')
    await flushPromises()

    expect(wrapper.find('details').exists()).toBe(true)
    expect(wrapper.find('details').attributes('open')).toBeDefined()
    expect(wrapper.find('details').text()).toContain('admin.accounts.thinkingProcess')
    expect(wrapper.find('details').text()).toContain('先分析题目')

    stream.push('data: {"type":"thinking","text":"，再作答"}\n')
    await flushPromises()
    expect(wrapper.find('details').text()).toContain('先分析题目，再作答')

    stream.push('data: {"type":"content","text":"最终答案"}\n')
    stream.push('data: {"type":"test_complete","success":true}\n')
    stream.end()
    await run
    await flushPromises()

    const settled = wrapper.find('details')
    expect(settled.exists()).toBe(true)
    expect(settled.attributes('open')).toBeUndefined()
    expect(settled.text()).toContain('先分析题目')

    const lines = ((wrapper.vm as any).outputLines as Array<{ text: string }>).map((line) => line.text)
    expect(lines.some((text) => text.includes('最终答案'))).toBe(true)
    expect(lines.some((text) => text.includes('先分析题目'))).toBe(false)

    ;(wrapper.vm as any).copyOutput()
    expect(copyToClipboard).toHaveBeenCalledTimes(1)
    const copied = copyToClipboard.mock.calls[0][0] as string
    expect(copied).toContain('最终答案')
    expect(copied).not.toContain('先分析题目')
  })

  it('测试出错时也收起思考过程', async () => {
    const stream = createControllableStream()
    global.fetch = vi.fn().mockResolvedValue(stream.response) as any

    const wrapper = mountModal({
      id: 8,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    const run = (wrapper.vm as any).startTest()
    await flushPromises()

    stream.push('data: {"type":"thinking","text":"正在思考"}\n')
    await flushPromises()
    expect(wrapper.find('details').attributes('open')).toBeDefined()

    stream.push('data: {"type":"error","error":"upstream 500"}\n')
    stream.end()
    await run
    await flushPromises()

    expect(wrapper.find('details').exists()).toBe(true)
    expect(wrapper.find('details').attributes('open')).toBeUndefined()
  })

  it('没有 thinking 事件时不渲染思考区', async () => {
    global.fetch = vi.fn().mockResolvedValue({
      ok: true,
      body: {
        getReader: () => {
          const encoder = new TextEncoder()
          const chunks = [
            encoder.encode('data: {"type":"content","text":"hi"}\n'),
            encoder.encode('data: {"type":"test_complete","success":true}\n')
          ]
          let index = 0
          return {
            read: vi.fn(async () =>
              index < chunks.length ? { done: false, value: chunks[index++] } : { done: true }
            )
          }
        }
      }
    } as unknown as Response) as any

    const wrapper = mountModal({
      id: 9,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
    await (wrapper.vm as any).startTest()
    await flushPromises()

    expect(wrapper.find('details').exists()).toBe(false)
  })

  it('TypeSafe 账号同样开放全部七档，不再显示不支持文案', async () => {
    const wrapper = mountModal({
      id: 10,
      name: 'TypeSafe Key',
      platform: 'typesafe',
      type: 'apikey',
      status: 'active'
    })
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

  it('测试进行中禁用思考强度下拉，结束后恢复可选', async () => {
    const stream = createControllableStream()
    global.fetch = vi.fn().mockResolvedValue(stream.response) as any

    const wrapper = mountModal({
      id: 12,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    const run = (wrapper.vm as any).startTest()
    await flushPromises()
    expect(
      findSelectWithText(wrapper, 'admin.accounts.reasoningEffortDefault')!.attributes('data-disabled')
    ).toBe('yes')

    stream.push('data: {"type":"test_complete","success":true}\n')
    stream.end()
    await run
    await flushPromises()

    expect(
      findSelectWithText(wrapper, 'admin.accounts.reasoningEffortDefault')!.attributes('data-disabled')
    ).toBe('no')
  })

  it('支持思考强度时仍可选择，且弹框加宽、终端加高', async () => {
    const wrapper = mountModal({
      id: 11,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect(wrapper.text()).toContain('admin.accounts.reasoningEffortHint')

    const effortSelect = findSelectWithText(wrapper, 'admin.accounts.reasoningEffortDefault')
    expect(effortSelect).toBeTruthy()
    expect(effortSelect!.attributes('data-disabled')).toBe('no')
    expect(effortSelect!.text()).toContain('high')

    // 弹框宽度与终端高度
    expect(wrapper.find('[width="wide"]').exists()).toBe(true)
    const terminal = wrapper.find('[class*="max-h-[48vh]"]')
    expect(terminal.exists()).toBe(true)
    expect(terminal.classes()).toContain('min-h-[240px]')
  })
})
