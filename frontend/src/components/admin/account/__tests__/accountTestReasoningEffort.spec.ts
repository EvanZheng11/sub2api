import { describe, expect, it } from 'vitest'
import { accountTestReasoningEffortOptions } from '../accountTestReasoningEffort'

/** 统一契约：两个测试弹框都返回标准七档，顺序固定。 */
const ALL_LEVELS = ['none', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max']

describe('测试弹框 reasoning effort 统一档位', () => {
  it('固定返回全部七档且顺序不变', () => {
    expect(accountTestReasoningEffortOptions()).toEqual(ALL_LEVELS)
  })

  it('与平台、模型、账号类型、测试模式无关：任意调用结果相同', () => {
    // 旧实现按平台/模型/模式收窄档位，用户要求测试路径全部开放，这里锁定契约。
    const runs = Array.from({ length: 3 }, () => accountTestReasoningEffortOptions())
    for (const options of runs) expect(options).toEqual(ALL_LEVELS)
  })

  it('返回副本，调用方改动不会污染共享常量', () => {
    const options = accountTestReasoningEffortOptions()
    options.pop()
    expect(accountTestReasoningEffortOptions()).toEqual(ALL_LEVELS)
  })
})
