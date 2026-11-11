import { REASONING_EFFORT_LEVELS } from '@/constants/channel'

/**
 * 管理端两个测试弹框（账号测试、题库测试）统一的 reasoning effort 档位。
 *
 * 用户要求测试路径不再按平台、模型、账号类型或测试模式限制档位：一律开放标准
 * 七档，选定的档位按接口协议发送，是否接受由上游决定。组件在此基础上额外提供
 * 「默认」（空值），空值不发送 reasoning_effort 字段。
 */
export function accountTestReasoningEffortOptions(): string[] {
  return [...REASONING_EFFORT_LEVELS]
}
