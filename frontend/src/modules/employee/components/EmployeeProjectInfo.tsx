import { useState, type ReactNode } from 'react'
import { formatDate } from '@/utils/date'
import { Button, Input, Modal, Select, Skeleton, Tabs, Tag } from 'antd'
import { PlusOutlined as AddIcon, DeleteOutlined as DeleteIcon } from '@ant-design/icons'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { certificationApi, clientCertificationApi, type EmployeeClientCertification, type EmployeeProjectCertification } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { useToast, clientLabel } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { Box, Field, Text } from '@/ui'

interface EmployeeProjectInfoProps {
  employeeId: number
  employeeName: string
}

interface Cert {
  id: number
  level: string
  certified_at: string
  notes?: string
}

// The colour of the level tag: antd has no `primary` / `secondary`, it has the palette names.
const TAG_COLORS = { primary: 'blue', secondary: 'purple' } as const

// One client or project with the certifications held there.
function CertGroup({ title, action, certs, color, onDelete }: {
  title: string
  action?: ReactNode
  certs: Cert[]
  color: 'primary' | 'secondary'
  onDelete: (id: number) => void
}) {
  const { t } = useTranslation()
  return (
    <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: '12px', overflow: 'hidden' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, px: 1.5, py: 0.75, bgcolor: 'grey.50', borderBottom: '1px solid', borderColor: 'divider' }}>
        <Text variant="subtitle2" noWrap sx={{ minWidth: 0 }}>{title}</Text>
        {action}
      </Box>
      {certs.map((cert) => (
        <Box
          key={cert.id}
          sx={{ display: 'flex', alignItems: 'center', gap: 1.5, px: 1.5, py: 0.75, borderBottom: '1px solid', borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}
        >
          <Tag color={TAG_COLORS[color]}>{cert.level}</Tag>
          <Text variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>{formatDate(cert.certified_at)}</Text>
          <Text variant="caption" noWrap sx={{ flex: 1, minWidth: 0 }}>{cert.notes}</Text>
          <Button type="text" size="small" aria-label={t('common.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => onDelete(cert.id)} />
        </Box>
      ))}
    </Box>
  )
}

export function EmployeeProjectInfo({ employeeId, employeeName }: EmployeeProjectInfoProps) {
  const { t } = useTranslation()
  const [tabValue, setTabValue] = useState(0)
  const [certDialogOpen, setCertDialogOpen] = useState(false)
  const [clientCertDialogOpen, setClientCertDialogOpen] = useState(false)
  const [selectedProjectId, setSelectedProjectId] = useState<number>(0)
  const [selectedClientId, setSelectedClientId] = useState<number>(0)
  const [certForm, setCertForm] = useState({
    level: '',
    certified_at: '',
    notes: '',
  })
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data: allCertsData, isLoading: certsLoading } = useQuery({
    queryKey: ['certifications', 'all', employeeId],
    queryFn: () => certificationApi.getAllByEmployee(employeeId),
    enabled: employeeId > 0,
  })

  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'options'],
    queryFn: () => projectApi.options({ limit: 500 }),
  })

  const createCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; project_id: number; level: string; certified_at: string; notes?: string }) =>
      certificationApi.create(data),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.projectCreateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.projectCreateFailed'))),
  })

  const createClientCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; client_id: number; level: string; certified_at: string; notes?: string }) =>
      clientCertificationApi.create(data),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.clientCreateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setClientCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.clientCreateFailed'))),
  })

  const deleteCertMutation = useMutation({
    mutationFn: (id: number) => certificationApi.delete(id),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.projectDeleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.projectDeleteFailed'))),
  })

  const deleteClientCertMutation = useMutation({
    mutationFn: (id: number) => clientCertificationApi.delete(id),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.clientDeleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.clientDeleteFailed'))),
  })

  const clientCerts = allCertsData?.success ? allCertsData.data.client_certifications : []
  const projectCerts = allCertsData?.success ? allCertsData.data.project_certifications : []

  const clientCertsByClient = allCertsData?.success ? allCertsData.data.client_certifications_by_client || {} : {}
  const projectCertsByProject = allCertsData?.success ? allCertsData.data.project_certifications_by_project || {} : {}

  const clients = (() => {
    const clientMap = new Map<number, { id: number; name: string; shortName?: string }>()
    const projects = projectsData?.success ? projectsData.data : []
    projects.forEach(p => {
      if (p.client_name) {
        clientMap.set(p.client_id, { id: p.client_id, name: p.client_name, shortName: p.client_short_name })
      }
    })
    return Array.from(clientMap.values())
  })()

  const isLoading = certsLoading

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Skeleton active title={{ width: '30%' }} paragraph={false} />
        <Skeleton.Node active style={{ width: '100%', height: 100 }} />
        <Skeleton active title={{ width: '30%' }} paragraph={false} />
        <Skeleton.Node active style={{ width: '100%', height: 100 }} />
      </Box>
    )
  }

  return (
    <Box>
      <Tabs
        activeKey={String(tabValue)}
        onChange={(key) => setTabValue(Number(key))}
        style={{ marginBottom: 16 }}
        items={[
          { key: '0', label: t('employeeCert.tab.client', { count: clientCerts.length }) },
          { key: '1', label: t('employeeCert.tab.project', { count: projectCerts.length }) },
        ]}
      />

      {/* Client Certifications */}
      {tabValue === 0 && (
        <Box>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
            <Text variant="subtitle2" color="text.secondary">
              {t('employeeCert.client.subtitle')}
            </Text>
            <Button
              size="small"
              icon={<AddIcon aria-hidden />}
              onClick={() => setClientCertDialogOpen(true)}
            >
              {t('employeeCert.client.addBtn')}
            </Button>
          </Box>

          {clientCerts.length === 0 ? (
            <Text variant="body2" color="text.secondary" sx={{ py: 3, textAlign: 'center', border: '1px dashed', borderColor: 'divider', borderRadius: '12px' }}>
              {t('employeeCert.client.noData')}
            </Text>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              {Object.entries(clientCertsByClient).map(([clientId, certs]) => (
                <CertGroup
                  key={clientId}
                  title={(certs[0] as EmployeeClientCertification)?.client?.name || t('employeeCert.client.fallback', { id: clientId })}
                  certs={certs as EmployeeClientCertification[]}
                  color="primary"
                  onDelete={(id) => deleteClientCertMutation.mutate(id)}
                />
              ))}
            </Box>
          )}
        </Box>
      )}

      {/* Project Certifications */}
      {tabValue === 1 && (
        <Box>
          <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
            {t('employeeCert.project.subtitle')}
          </Text>

          {projectCerts.length === 0 ? (
            <Text variant="body2" color="text.secondary" sx={{ py: 3, textAlign: 'center', border: '1px dashed', borderColor: 'divider', borderRadius: '12px' }}>
              {t('employeeCert.project.noData')}
            </Text>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              {Object.entries(projectCertsByProject).map(([projectId, certs]) => (
                <CertGroup
                  key={projectId}
                  title={(certs[0] as EmployeeProjectCertification)?.project?.name || t('employeeCert.project.fallback', { id: projectId })}
                  action={
                    <Button
                      size="small"
                      onClick={() => {
                        setSelectedProjectId(Number(projectId))
                        setCertDialogOpen(true)
                      }}
                    >
                      {t('employeeCert.project.addBtn')}
                    </Button>
                  }
                  certs={certs as EmployeeProjectCertification[]}
                  color="secondary"
                  onDelete={(id) => deleteCertMutation.mutate(id)}
                />
              ))}
            </Box>
          )}
        </Box>
      )}

      {/* Add Project Cert Dialog */}
      <Modal
        open={certDialogOpen}
        title={t('employeeCert.dialog.addProject', { name: employeeName })}
        width={480}
        onCancel={() => setCertDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setCertDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            onClick={() => {
              if (!certForm.level || !certForm.certified_at) {
                toast.error(t('employeeCert.toast.levelAndDateRequired'))
                return
              }
              createCertMutation.mutate({
                employee_id: employeeId,
                project_id: selectedProjectId,
                level: certForm.level,
                certified_at: certForm.certified_at,
                notes: certForm.notes,
              })
            }}
            disabled={createCertMutation.isPending}
          >
            {t('common.action.create')}
          </Button>,
        ]}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Field label={t('employeeCert.field.level')} required>
            <Input
              value={certForm.level}
              onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
              placeholder={t('employeeCert.field.levelPlaceholder')}
            />
          </Field>
          <Field label={t('employeeCert.field.certDate')} required>
            <Input
              type="date"
              value={certForm.certified_at}
              onChange={(e) => setCertForm({ ...certForm, certified_at: e.target.value })}
            />
          </Field>
          <Field label={t('employeeCert.field.notes')}>
            <Input.TextArea
              value={certForm.notes}
              onChange={(e) => setCertForm({ ...certForm, notes: e.target.value })}
              autoSize={{ minRows: 2 }}
            />
          </Field>
        </Box>
      </Modal>

      {/* Add Client Cert Dialog */}
      <Modal
        open={clientCertDialogOpen}
        title={t('employeeCert.dialog.addClient', { name: employeeName })}
        width={480}
        onCancel={() => setClientCertDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setClientCertDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            onClick={() => {
              if (!selectedClientId || !certForm.level || !certForm.certified_at) {
                toast.error(t('employeeCert.toast.clientLevelDateRequired'))
                return
              }
              createClientCertMutation.mutate({
                employee_id: employeeId,
                client_id: selectedClientId,
                level: certForm.level,
                certified_at: certForm.certified_at,
                notes: certForm.notes,
              })
            }}
            disabled={createClientCertMutation.isPending}
          >
            {t('common.action.create')}
          </Button>,
        ]}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Field label={t('employeeCert.field.client')} required>
            <Select
              value={selectedClientId}
              onChange={(value: number) => setSelectedClientId(value)}
              options={clients.map((client) => ({ value: client.id, label: clientLabel(client.shortName, client.name) }))}
            />
          </Field>
          <Field label={t('employeeCert.field.level')} required>
            <Input
              value={certForm.level}
              onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
              placeholder={t('employeeCert.field.levelPlaceholder')}
            />
          </Field>
          <Field label={t('employeeCert.field.certDate')} required>
            <Input
              type="date"
              value={certForm.certified_at}
              onChange={(e) => setCertForm({ ...certForm, certified_at: e.target.value })}
            />
          </Field>
          <Field label={t('employeeCert.field.notes')}>
            <Input.TextArea
              value={certForm.notes}
              onChange={(e) => setCertForm({ ...certForm, notes: e.target.value })}
              autoSize={{ minRows: 2 }}
            />
          </Field>
        </Box>
      </Modal>
    </Box>
  )
}
