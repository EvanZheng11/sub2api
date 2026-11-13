/**
 * 普通用户只读定时测试 API
 * 仅提供计划与结果的查询能力：新建、启停、立即执行、删除等管理动作只存在于 admin 接口。
 */

import { apiClient } from './client'
import type { ScheduledTestPlan, ScheduledTestResult } from '@/types'

/**
 * 查询定时测试计划（字段与管理端列表一致）
 * @param testQuestionId - 题目 ID；省略时返回全部计划（「全部」标签）
 * @param limit - 可选返回条数上限
 * @returns 计划列表（含 account_name / question_title 展示字段）
 */
export async function listPlans(
  testQuestionId?: number,
  limit?: number
): Promise<ScheduledTestPlan[]> {
  const params: Record<string, number> = {}
  if (testQuestionId) params.test_question_id = testQuestionId
  if (limit) params.limit = limit
  const { data } = await apiClient.get<ScheduledTestPlan[]>('/scheduled-test-plans', {
    params: Object.keys(params).length > 0 ? params : undefined
  })
  return data ?? []
}

/**
 * 查询某条计划的历史测试结果
 * @param planId - 计划 ID
 * @param limit - 可选返回条数上限
 * @returns 结果列表（与管理端结果接口同结构）
 */
export async function listResults(planId: number, limit?: number): Promise<ScheduledTestResult[]> {
  const { data } = await apiClient.get<ScheduledTestResult[]>(
    `/scheduled-test-plans/${planId}/results`,
    {
      params: limit ? { limit } : undefined
    }
  )
  return data ?? []
}

// 只读接口集合：刻意不提供任何写方法，避免普通用户误用管理动作。
export const scheduledTestsAPI = {
  listPlans,
  listResults
}

export default scheduledTestsAPI
