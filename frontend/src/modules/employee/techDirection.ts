// What a person works on, read from the stacks they carry. The stack names are the ones in tech_stack_configs: the
// dictionary is the source, this is the one place that says which side of the product each stack belongs to.
export type TechDirection = 'frontend' | 'backend' | 'fullstack' | 'mobile' | 'data' | 'ops'

type Side = Exclude<TechDirection, 'fullstack'>

// A stack with no side of its own (a database, a cache) is not listed: MySQL next to React must not turn a frontend
// developer into a 全栈, and a person carrying only a database has no direction rather than a wrong one.
const STACK_SIDE: Record<string, Side> = {
  // 前端
  react: 'frontend', vue: 'frontend', angular: 'frontend', svelte: 'frontend',
  javascript: 'frontend', typescript: 'frontend', html: 'frontend', css: 'frontend',
  'next.js': 'frontend', nextjs: 'frontend', nuxt: 'frontend', 'react native': 'mobile',
  // 后端
  java: 'backend', go: 'backend', golang: 'backend', python: 'backend', php: 'backend',
  'node.js': 'backend', nodejs: 'backend', 'c#': 'backend', '.net': 'backend', rust: 'backend',
  ruby: 'backend', kotlin: 'mobile', swift: 'mobile',
  // 移动端
  ios: 'mobile', android: 'mobile', flutter: 'mobile', 'objective-c': 'mobile',
  // 数据
  '大数据': 'data', hadoop: 'data', spark: 'data', flink: 'data', hive: 'data', '数仓': 'data',
  // 运维
  kubernetes: 'ops', docker: 'ops', devops: 'ops', linux: 'ops', '运维': 'ops',
}

/** The side a single stack belongs to, or null when the stack says nothing about it. */
export function stackSide(stack: string): Side | null {
  return STACK_SIDE[stack.trim().toLowerCase()] ?? null
}

// Both a frontend and a backend stack read as 全栈; otherwise the first side in a fixed order, so that two people with
// the same stacks always read the same way. No recognised stack = no direction (the list draws a dash).
export function techDirection(stacks: readonly string[] | null | undefined): TechDirection | null {
  const sides = new Set<Side>()
  for (const stack of stacks ?? []) {
    const side = stackSide(stack)
    if (side) sides.add(side)
  }
  if (sides.size === 0) return null
  if (sides.has('frontend') && sides.has('backend')) return 'fullstack'
  for (const side of ['frontend', 'backend', 'mobile', 'data', 'ops'] as const) {
    if (sides.has(side)) return side
  }
  return null
}
