import { useLayoutEffect } from 'react'
import type { ReactNode } from 'react'
import { usePageActionsStore } from '@/store/pageActionsStore'

export function usePageActions(actions: ReactNode) {
  const setActions = usePageActionsStore((s) => s.setActions)
  useLayoutEffect(() => {
    setActions(actions)
  })
  useLayoutEffect(() => {
    return () => setActions(null)
  }, [])
}
