import { Loading } from '@/ui'

// Suspense fallback for lazily loaded route pages. The progressbar role is what the E2E settle
// helpers wait on, so it stays even though antd's Spin has no role of its own.
export function PageFallback() {
  return (
    <Loading sx={{ height: '100%', minHeight: 200 }} />
  )
}
