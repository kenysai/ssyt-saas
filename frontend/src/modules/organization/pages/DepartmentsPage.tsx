import { useState } from 'react'
import { Box, Tab, Tabs } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { DepartmentTreePage } from './DepartmentTreePage'
import { DepartmentSettings } from './DepartmentSettings'

// One entry for departments. Everyone can browse the tree and its members; people who may
// edit departments (department:edit) also get the editor, so the structure no longer has to
// be looked up in two places, one read-only and one under System settings.
export function DepartmentsPage() {
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('department:edit'))
  const [tab, setTab] = useState<'browse' | 'edit'>('browse')

  // Someone who loses the permission while on the editor tab falls back to browsing.
  const active = canEdit ? tab : 'browse'

  return (
    <Box>
      {canEdit && (
        <Tabs value={active} onChange={(_, v) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider' }}>
          <Tab value="browse" label={t('org.tab.browse')} />
          <Tab value="edit" label={t('org.tab.edit')} />
        </Tabs>
      )}
      {/* the gap under the tab bar; without one (no edit right) the panel's own padding is the only margin */}
      <Box sx={{ pt: canEdit ? 2 : 0 }}>
        {active === 'edit' ? <DepartmentSettings /> : <DepartmentTreePage />}
      </Box>
    </Box>
  )
}
