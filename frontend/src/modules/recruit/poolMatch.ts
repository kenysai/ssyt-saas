import type { Job, PoolCandidate } from './api'

// "Find people from the talent pool": how well a person of the pool fits a vacancy, by rules (ported from rims). It is
// not an AI score. It looks only at what the vacancy and the reserve record really say: the direction, the city, the
// years, the degree, the salary and the tags. A field the person has no value for is left out of the sum (it is
// reported as missing and costs nothing); fewer than two comparable fields give no score at all. A score the AI analysis
// once gave (ai_match_score) is never used in its place.

export type PoolMatchField = 'direction' | 'city' | 'years' | 'degree' | 'salary' | 'skills'

export interface PoolMatchResult {
  score: number | null // 0..100, null when fewer than two fields could be compared
  missing: PoolMatchField[] // the fields the vacancy asks for and the person has no value for
}

// The seam a smarter way of matching plugs into: the dialog asks a matcher, and only the rule matcher exists today.
export interface PoolMatcher {
  match(candidate: PoolCandidate, job: Job): PoolMatchResult
}

// The weights of the fields, out of 100 when every field could be compared.
const WEIGHT = { direction: 25, city: 20, years: 15, degree: 15, salary: 15, skills: 25 } as const

// The words of a vacancy's title or description that tell its direction; the first direction with a hit wins.
const DIRECTION_RULES: [string, string[]][] = [
  ['算法', ['算法', '机器学习', '深度学习', '大模型']],
  ['数据', ['数据', 'flink', 'spark', '数仓', 'bi']],
  ['测试', ['测试', 'qa', '质量']],
  ['产品', ['产品经理', '产品']],
  ['运营', ['运营']],
  ['设计', ['设计', 'ui', 'ux', '视觉']],
  ['前端', ['前端', 'react', 'vue']],
  ['后端', ['后端', 'java', 'go ', 'golang', 'python', '服务端']],
]

const DEGREE_RANK: Record<string, number> = { 其他: 0, 高中: 0, 中专: 0, 大专: 1, 专科: 1, 本科: 2, 硕士: 3, 博士: 4 }

// "20-30K", "25K", "20k~30k": the first two numbers as a range, one number as a point, no number as nothing.
export function parseSalaryRange(value: string | null | undefined): [number, number] | null {
  const nums = (String(value ?? '').match(/\d+(?:\.\d+)?/g) ?? []).map(Number)
  if (nums.length === 0) return null
  if (nums.length === 1) return [nums[0], nums[0]]
  return [Math.min(nums[0], nums[1]), Math.max(nums[0], nums[1])]
}

const titleAndText = (job: Pick<Job, 'title' | 'job_description'>) => `${job.title || ''} ${job.job_description || ''}`.toLowerCase()

export function inferJobDirection(job: Pick<Job, 'title' | 'job_description'>): string | null {
  const text = titleAndText(job)
  return DIRECTION_RULES.find(([, words]) => words.some((w) => text.includes(w)))?.[0] ?? null
}

// "3 年以上" / "3年及以上" / "3年+" is 3; "3-5 年" is 3.
export function inferRequiredYears(job: Pick<Job, 'job_description'>): number | null {
  const text = job.job_description || ''
  const atLeast = text.match(/(\d+)\s*年(?:以上|及以上|\+)/)
  if (atLeast) return Number(atLeast[1])
  const range = text.match(/(\d+)\s*[-–—~～至到]\s*(\d+)\s*年/)
  return range ? Number(range[1]) : null
}

export function inferRequiredDegree(job: Pick<Job, 'title' | 'job_description'>): string | null {
  const text = `${job.title || ''} ${job.job_description || ''}`
  if (text.includes('博士')) return '博士'
  if (text.includes('硕士')) return '硕士'
  if (text.includes('本科')) return '本科'
  if (text.includes('大专') || text.includes('专科')) return '大专'
  return null
}

// The highest degree of a person's parsed resume ('' when it was not parsed or says none).
export function degreeOf(education: unknown): string {
  const d = education && typeof education === 'object' ? (education as { highest_degree?: unknown }).highest_degree : undefined
  return typeof d === 'string' ? d.trim() : ''
}

const overlap = (a: [number, number], b: [number, number]) => a[0] <= b[1] && b[0] <= a[1]
const clamp01 = (n: number) => Math.max(0, Math.min(1, n))

export function ruleMatch(candidate: PoolCandidate, job: Job): PoolMatchResult {
  const checks: { weight: number; ratio: number }[] = []
  const missing: PoolMatchField[] = []
  const add = (weight: number, ratio: number) => checks.push({ weight, ratio: clamp01(ratio) })

  const jobDirection = inferJobDirection(job)
  if (jobDirection) {
    if (candidate.reserve_direction) add(WEIGHT.direction, candidate.reserve_direction === jobDirection ? 1 : 0)
    else missing.push('direction')
  }

  if (job.district_code || job.base_location) {
    // Both sides pinned to the dictionary: 同城 or not, by the code (a province under its cities is not the same city).
    // One side without a code (an older record, a city the dictionary does not have) falls back to the texts, which is
    // the comparison everybody used before there were codes.
    if (job.district_code && candidate.district_code) {
      add(WEIGHT.city, candidate.district_code === job.district_code ? 1 : 0)
    } else {
      const city = candidate.district_name || candidate.base_city
      const jobCity = job.district_name || job.base_location
      if (city && city !== '未知' && jobCity) add(WEIGHT.city, city.includes(jobCity) || jobCity.includes(city) ? 1 : 0)
      else missing.push('city')
    }
  }

  const requiredYears = inferRequiredYears(job)
  if (requiredYears != null) {
    const years = candidate.years_of_experience
    if (years != null && years > 0) add(WEIGHT.years, years >= requiredYears ? 1 : years / requiredYears)
    else missing.push('years')
  }

  const requiredDegree = inferRequiredDegree(job)
  if (requiredDegree) {
    const degree = degreeOf(candidate.education)
    if (degree) add(WEIGHT.degree, (DEGREE_RANK[degree] ?? 0) >= DEGREE_RANK[requiredDegree] ? 1 : 0)
    else missing.push('degree')
  }

  if (job.salary_min != null || job.salary_max != null) {
    const jobRange: [number, number] = [job.salary_min ?? Number.NEGATIVE_INFINITY, job.salary_max ?? Number.POSITIVE_INFINITY]
    const range = parseSalaryRange(candidate.expected_salary)
    if (range) add(WEIGHT.salary, overlap(jobRange, range) ? 1 : 0)
    else missing.push('salary')
  }

  const tags = candidate.reserve_tags ?? []
  const jobText = titleAndText(job)
  if (jobText.trim()) {
    if (tags.length > 0) {
      const hits = tags.filter((tag) => jobText.includes(String(tag).toLowerCase())).length
      add(WEIGHT.skills, hits / Math.min(tags.length, 3))
    } else {
      missing.push('skills')
    }
  }

  const denominator = checks.reduce((sum, c) => sum + c.weight, 0)
  const numerator = checks.reduce((sum, c) => sum + c.weight * c.ratio, 0)
  return { score: checks.length >= 2 && denominator ? Math.round((numerator / denominator) * 100) : null, missing }
}

export const ruleMatcher: PoolMatcher = { match: ruleMatch }

export type MatchTier = 'strong' | 'ok' | 'low' | 'none'

// >= 85 strong, 70..84 worth considering, below that low; no score is not yet calculated.
export function matchTier(score: number | null): MatchTier {
  if (score == null) return 'none'
  if (score >= 85) return 'strong'
  if (score >= 70) return 'ok'
  return 'low'
}

// ---------------------------------------------------------------- the filters of the dialog

export type YearsFilter = '' | '0-3' | '3-5' | '5-8' | '8+'
export type SalaryFilter = '' | '0-20' | '20-30' | '30-40' | '40+'

export function passesYears(years: number | null | undefined, filter: YearsFilter): boolean {
  if (!filter) return true
  if (years == null || !(years > 0)) return false
  if (filter === '0-3') return years < 3
  if (filter === '3-5') return years >= 3 && years < 5
  if (filter === '5-8') return years >= 5 && years < 8
  return years >= 8
}

export function passesSalary(value: string | null | undefined, filter: SalaryFilter): boolean {
  if (!filter) return true
  const range = parseSalaryRange(value)
  if (!range) return false
  if (filter === '0-20') return range[0] <= 20
  if (filter === '20-30') return range[0] < 30 && range[1] >= 20
  if (filter === '30-40') return range[0] < 40 && range[1] >= 30
  return range[1] >= 40
}
