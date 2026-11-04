import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import i18n from 'i18next'
import { renderWithProviders } from '@/test/render'
import { departmentApi, type Department, type DepartmentUsage } from '../api'
import { DepartmentDeleteDialog } from './DepartmentDeleteDialog'

const bu: Department = { id: 3, name: '研发中心', order_index: 1, created_at: '', updated_at: '' }
const empty = { member_count: 0, mapping_count: 0, child_count: 0, project_count: 0 }

afterEach(() => vi.restoreAllMocks())

const show = (usage: Partial<DepartmentUsage>) => {
  vi.spyOn(departmentApi, 'usage').mockResolvedValue({ success: true, data: { ...empty, ...usage } })
  renderWithProviders(<DepartmentDeleteDialog department={bu} departments={[bu]} onClose={() => {}} onDeleted={() => {}} />)
}

// Projects are attributed to a BU by id and are not handed over with the people, so a BU that still carries them is
// refused before the user fills in a move target that could not work.
describe('DepartmentDeleteDialog: a BU that projects still belong to', () => {
  it('says why and offers no way to delete or move it', async () => {
    show({ project_count: 3, member_count: 2 })
    expect(await screen.findByText(i18n.t('deptSettings.delete.hasProjects', { name: '研发中心', count: 3 }))).toBeInTheDocument()
    expect(screen.getByRole('button', { name: i18n.t('common.action.delete') })).toBeDisabled()
    expect(screen.queryByLabelText(i18n.t('deptSettings.delete.moveTo'))).not.toBeInTheDocument()
  })

  it('still asks where to move the people of a department that carries no projects', async () => {
    show({ member_count: 2 })
    expect(await screen.findByText(i18n.t('deptSettings.delete.inUse', { name: '研发中心', members: 2, mappings: 0 }))).toBeInTheDocument()
    expect(screen.getByLabelText(new RegExp(i18n.t('deptSettings.delete.moveTo')))).toBeInTheDocument()
    expect(screen.queryByText(i18n.t('deptSettings.delete.hasProjects', { name: '研发中心', count: 0 }))).not.toBeInTheDocument()
  })
})
