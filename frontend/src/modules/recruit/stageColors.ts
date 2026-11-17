import type { CandidateStatus } from './api'

// The colour of a stage, in one place. The list chip and the board's column head read it, and so does the funnel:
// a stage used to be three different colours (待录用 was blue on the list, green on the board and purple in the
// funnel).
//
// antd's own tag colours on purpose — a chip is a light ground with a dark word on it, the way every other status in
// the app reads (员工, 项目, 资产). The funnel draws its bars in the palette tone of the same hue, so the two agree:
// 面试中 is 'processing', which reads the theme's info colour, the blue of the funnel's 进入面试 bar; 待录用 is
// purple, the tone of its 待录用 bar.
//
//   待审 灰 · 待约面 品红 · 面试中 天蓝 · 待录用 紫 · 待入职 橙 · 已入职 绿 · 淘汰 红
const CANDIDATE_STATUS_COLOR: Record<CandidateStatus, string> = {
  待审: 'default',
  待约面: 'magenta',
  面试中: 'processing',
  待录用: 'purple',
  待入职: 'warning',
  已入职: 'success',
  淘汰: 'error',
}

export const candidateStatusColor = (status: CandidateStatus): string => CANDIDATE_STATUS_COLOR[status] ?? 'default'
