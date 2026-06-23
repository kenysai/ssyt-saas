import { create } from 'zustand'
import type { ReactNode } from 'react'

interface PageActionsStore {
  actions: ReactNode
  setActions: (actions: ReactNode) => void
}

export const usePageActionsStore = create<PageActionsStore>((set) => ({
  actions: null,
  setActions: (actions) => set({ actions }),
}))
