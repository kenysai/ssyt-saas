import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Approval Types
export type ApprovalType = 'offer' | 'resignation' | 'transfer' | 'leave' | 'expense'
export type ApprovalStatus = 'pending' | 'approved' | 'rejected' | 'cancelled'

export interface Approval {
  id: number
  business_type: ApprovalType
  business_id: number
  wecom_instance_id?: string
  approval_status: ApprovalStatus
  title: string
  initiator_id?: number
  approver_userids?: string[]
  raw_payload?: Record<string, unknown>
  started_at: string
  completed_at?: string
  callback_received_at?: string
}

export interface InitiateApprovalRequest {
  business_type: ApprovalType
  business_id: number
  title: string
  initiator_id: number
  template_id?: string
  form_data?: Record<string, unknown>
  approver_userids?: string[]
}

export interface ApprovalFilter {
  type?: ApprovalType
  status?: ApprovalStatus
  initiator_id?: number
  page?: number
  page_size?: number
}

// Calendar Types
export interface CalendarEvent {
  id: number
  wecom_calendar_id?: string
  title: string
  description?: string
  organizer_id: number
  start_time: string
  end_time: string
  location?: string
  meeting_url?: string
  status: 'scheduled' | 'cancelled' | 'completed'
  reminder_minutes: number
  is_all_day: boolean
  created_at: string
  updated_at: string
  attendees?: EventAttendee[]
  organizer?: {
    id: number
    name: string
  }
}

export interface EventAttendee {
  id: number
  event_id: number
  employee_id: number
  response_status: 'pending' | 'accepted' | 'declined' | 'tentative'
  responded_at?: string
  employee?: {
    id: number
    name: string
    avatar?: string
  }
}

export interface CreateCalendarEventRequest {
  title: string
  description?: string
  organizer_id: number
  start_time: string
  end_time: string
  location?: string
  meeting_url?: string
  reminder_minutes?: number
  is_all_day?: boolean
  attendee_ids?: number[]
}

export interface CalendarEventFilter {
  organizer_id?: number
  status?: string
  start_date?: string
  end_date?: string
  page?: number
  page_size?: number
}

// Notification Types
export type NotificationType = 'text' | 'markdown' | 'template_card'

export interface Notification {
  id: number
  notification_type: NotificationType
  to_userids: string[]
  to_partyids?: string[]
  to_tagids?: string[]
  content: string
  title?: string
  template_id?: string
  template_data?: Record<string, unknown>
  send_status: 'pending' | 'sent' | 'failed'
  error_message?: string
  sent_at?: string
  created_by?: number
  created_at: string
}

export interface SendNotificationRequest {
  notification_type: NotificationType
  to_userids: string[]
  to_partyids?: string[]
  to_tagids?: string[]
  content: string
  title?: string
  template_id?: string
  template_data?: Record<string, unknown>
}

// Org Sync Types
export interface SyncRecord {
  id: number
  sync_type: 'department' | 'employee' | 'full' // 'full' only on runs made before the combined sync was removed
  status: 'pending' | 'running' | 'completed' | 'failed'
  total_count: number
  success_count: number
  fail_count: number
  error_message?: string
  details_json?: Record<string, unknown>
  started_at: string
  completed_at?: string
  triggered_by: string
}

export type PendingChangeType = 'create' | 'conflict' | 'remove'
export type PendingChangeStatus = 'pending' | 'approved' | 'rejected' | 'superseded'

// What a batch approval did: `skipped` are the staged changes it could not apply — they stay pending, so the review
// page can say why they are still in the list instead of reporting a clean success over them.
export interface ApproveAllNewResult {
  synced_record_id: number
  applied: number
  skipped?: { id: number; entity_type: string; wecom_id: string; name?: string; reason: string }[]
}

export interface PendingChange {
  id: number
  sync_record_id: number
  entity_type: 'department' | 'employee'
  wecom_id: string
  local_entity_id?: number
  change_type: PendingChangeType
  proposed_data: Record<string, unknown>
  current_data?: Record<string, unknown>
  diff_fields: string[]
  status: PendingChangeStatus
  reviewed_by?: string
  reviewed_at?: string
  created_at: string
}

export interface PendingChangeFilter {
  sync_record_id?: number
  status?: PendingChangeStatus
  entity_type?: 'department' | 'employee'
  sort?: string
  order?: 'asc' | 'desc'
  page?: number
  page_size?: number
}

export interface PendingChangeListResponse {
  items: PendingChange[]
  total: number
  page: number
  page_size: number
  department_names?: Record<string, string>
  local_department_names?: Record<string, string>
  local_employee_names?: Record<string, string>
  // WeCom department id -> the local department it is mapped to; a WeCom department missing from it has no local
  // counterpart yet, so approving will not put anyone in it.
  wx_department_map?: Record<string, string>
}

// Outbound push (this system -> WeCom address book). The preview compares local employees with the members WeCom
// returned; the apply writes the selected ones. Nobody is created twice: an employee whose userid is already in WeCom
// is an update.
export type OutboundAction = 'create' | 'update' | 'archive'

export interface OutboundChange {
  field: string
  from: string
  to: string
}

export interface OutboundItem {
  action: OutboundAction
  employee_id: number
  employee_no: string
  name: string
  wecom_userid: string
  wx_department_ids: number[] | null
  main_department_id: number
  changes: OutboundChange[] | null
  problems: string[] | null
}

export interface OutboundSummary {
  wecom_members: number
  local_employees: number
  create: number
  update: number
  archive: number
  unchanged: number
  with_problems: number
  wecom_only: number
  read_failures: number
}

export interface OutboundPreview {
  generated_at?: string
  summary: OutboundSummary
  problems: string[] | null
  department_names: Record<string, string> | null
  items: OutboundItem[] | null
}

export type OutboundApplyStatus = 'applied' | 'failed' | 'refused' | 'skipped'

export interface OutboundApplyItem {
  employee_id: number
  employee_no: string
  action: string
  status: OutboundApplyStatus
  wecom_userid: string
  message: string
}

export interface OutboundApplyResult {
  applied: number
  failed: number
  refused: number
  skipped: number
  results: OutboundApplyItem[]
}

// API
// Which local department each WeCom department stands for (see the department mapping page).
export interface LocalDepartmentRef {
  id: number
  name: string
  path: string
}

export interface DepartmentMapItem {
  wx_dept_id: number
  name: string
  parent_wx_dept_id: number
  path: string
  employee_count: number // employees whose main department it is
  mapped: LocalDepartmentRef | null
  suggestion: { department: LocalDepartmentRef; reason: 'same_name_and_parent' | 'same_name' } | null
}

export interface DepartmentMapView {
  items: DepartmentMapItem[]
  departments: LocalDepartmentRef[]
}

export interface DepartmentMapChange {
  wx_dept_id: number
  department_id: number | null // null removes the mapping
}

// Where a department that has a mapping differs from WeCom: its name, and which department it is under.
export interface DepartmentDiffItem {
  department_id: number
  local_name: string
  local_path: string
  wx_dept_id: number
  wx_name: string
  name_differs: boolean
  local_parent_id: number | null
  local_parent_path: string
  // same: already where WeCom has it; differs: can move there; unknown: WeCom's parent is not mapped; cycle: would end up
  // under one of its own sub-departments
  parent_status: 'same' | 'differs' | 'unknown' | 'cycle'
  wanted_parent_id: number | null // null with "differs" = the top level
  wanted_parent_path: string
}

export interface DepartmentDiffView {
  items: DepartmentDiffItem[]
  compared: number // mapped departments looked at
  ambiguous: number // left out: several WeCom departments stand for the same local one
}

export interface DepartmentDiffResult {
  renamed: number
  moved: number
  failed: { department_id: number; kind: 'name' | 'move'; reason: string }[]
}

export interface FillSample {
  employee_id: number
  name: string
  to?: string[]
}

export interface FillSummary {
  filled: number
  unmapped: number
  unknown: number
  already_have: number
  filled_samples: FillSample[] | null
  unmapped_samples: FillSample[] | null
}

// A sync call holds the connection until WeCom has been asked about every department and member; the
// client's default timeout is for ordinary requests.
const SYNC_TIMEOUT_MS = 10 * 60 * 1000

export const wecomApi = {
  // Approval endpoints
  approvals: {
    list: async (params?: ApprovalFilter): Promise<ApiResponse<PaginatedResponse<Approval>>> => {
      const query = new URLSearchParams()
      if (params?.type) query.set('type', params.type)
      if (params?.status) query.set('status', params.status)
      if (params?.initiator_id) query.set('initiator_id', String(params.initiator_id))
      if (params?.page) query.set('page', String(params.page))
      if (params?.page_size) query.set('page_size', String(params.page_size))
      return apiClient.get(`/api/wecom/approvals?${query}`) as Promise<ApiResponse<PaginatedResponse<Approval>>>
    },

    get: async (id: number): Promise<ApiResponse<Approval>> => {
      return apiClient.get(`/api/wecom/approvals/${id}`) as Promise<ApiResponse<Approval>>
    },

    initiate: async (data: InitiateApprovalRequest): Promise<ApiResponse<Approval>> => {
      return apiClient.post('/api/wecom/approvals', data) as Promise<ApiResponse<Approval>>
    },

    cancel: async (id: number): Promise<ApiResponse<null>> => {
      return apiClient.put(`/api/wecom/approvals/${id}/cancel`) as Promise<ApiResponse<null>>
    },
  },

  // Calendar endpoints
  calendar: {
    listEvents: async (params?: CalendarEventFilter): Promise<ApiResponse<PaginatedResponse<CalendarEvent>>> => {
      const query = new URLSearchParams()
      if (params?.organizer_id) query.set('organizer_id', String(params.organizer_id))
      if (params?.status) query.set('status', params.status)
      if (params?.start_date) query.set('start_date', params.start_date)
      if (params?.end_date) query.set('end_date', params.end_date)
      if (params?.page) query.set('page', String(params.page))
      if (params?.page_size) query.set('page_size', String(params.page_size))
      return apiClient.get(`/api/wecom/calendar/events?${query}`) as Promise<ApiResponse<PaginatedResponse<CalendarEvent>>>
    },

    getEvent: async (id: number): Promise<ApiResponse<CalendarEvent>> => {
      return apiClient.get(`/api/wecom/calendar/events/${id}`) as Promise<ApiResponse<CalendarEvent>>
    },

    createEvent: async (data: CreateCalendarEventRequest): Promise<ApiResponse<CalendarEvent>> => {
      return apiClient.post('/api/wecom/calendar/events', data) as Promise<ApiResponse<CalendarEvent>>
    },

    updateEvent: async (id: number, data: CreateCalendarEventRequest): Promise<ApiResponse<CalendarEvent>> => {
      return apiClient.put(`/api/wecom/calendar/events/${id}`, data) as Promise<ApiResponse<CalendarEvent>>
    },

    cancelEvent: async (id: number): Promise<ApiResponse<null>> => {
      return apiClient.put(`/api/wecom/calendar/events/${id}/cancel`) as Promise<ApiResponse<null>>
    },

    completeEvent: async (id: number): Promise<ApiResponse<null>> => {
      return apiClient.put(`/api/wecom/calendar/events/${id}/complete`) as Promise<ApiResponse<null>>
    },

    addAttendee: async (eventId: number, employeeId: number): Promise<ApiResponse<null>> => {
      return apiClient.post(`/api/wecom/calendar/events/${eventId}/attendees`, { employee_id: employeeId }) as Promise<ApiResponse<null>>
    },

    removeAttendee: async (eventId: number, employeeId: number): Promise<ApiResponse<null>> => {
      return apiClient.delete(`/api/wecom/calendar/events/${eventId}/attendees/${employeeId}`) as Promise<ApiResponse<null>>
    },

    getUpcoming: async (employeeId: number): Promise<ApiResponse<CalendarEvent[]>> => {
      return apiClient.get(`/api/wecom/calendar/upcoming?employee_id=${employeeId}`) as Promise<ApiResponse<CalendarEvent[]>>
    },
  },

  // Notification endpoints
  notifications: {
    list: async (params?: {
      page?: number
      page_size?: number
    }): Promise<ApiResponse<PaginatedResponse<Notification>>> => {
      const query = new URLSearchParams()
      if (params?.page) query.set('page', String(params.page))
      if (params?.page_size) query.set('page_size', String(params.page_size))
      return apiClient.get(`/api/wecom/notifications?${query}`) as Promise<ApiResponse<PaginatedResponse<Notification>>>
    },

    get: async (id: number): Promise<ApiResponse<Notification>> => {
      return apiClient.get(`/api/wecom/notifications/${id}`) as Promise<ApiResponse<Notification>>
    },

    send: async (data: SendNotificationRequest): Promise<ApiResponse<Notification>> => {
      return apiClient.post('/api/wecom/notifications', data) as Promise<ApiResponse<Notification>>
    },
  },

  // Org Sync endpoints
  sync: {
    listRecords: async (limit?: number): Promise<ApiResponse<SyncRecord[]>> => {
      const query = limit ? `?limit=${limit}` : ''
      return apiClient.get(`/api/wecom/sync/records${query}`) as Promise<ApiResponse<SyncRecord[]>>
    },

    getRecord: async (id: number): Promise<ApiResponse<SyncRecord>> => {
      return apiClient.get(`/api/wecom/sync/records/${id}`) as Promise<ApiResponse<SyncRecord>>
    },

    departments: async (): Promise<ApiResponse<SyncRecord>> => {
      // A full org sync asks WeCom about every department: longer than the client's default timeout, which
      // aborted the request mid-way and showed "cancelled" while part of the org had already been staged.
      return apiClient.post('/api/wecom/sync/departments', undefined, { timeout: SYNC_TIMEOUT_MS }) as Promise<ApiResponse<SyncRecord>>
    },

    employees: async (): Promise<ApiResponse<SyncRecord>> => {
      return apiClient.post('/api/wecom/sync/employees', undefined, { timeout: SYNC_TIMEOUT_MS }) as Promise<ApiResponse<SyncRecord>>
    },

    // How many departments / employees are already linked to WeCom.
    status: async (): Promise<ApiResponse<{ linked_departments: number; linked_employees: number }>> => {
      return apiClient.get('/api/wecom/sync/status') as Promise<ApiResponse<{ linked_departments: number; linked_employees: number }>>
    },

    listPending: async (params?: PendingChangeFilter): Promise<ApiResponse<PendingChangeListResponse>> => {
      const query = new URLSearchParams()
      if (params?.sync_record_id) query.set('sync_record_id', String(params.sync_record_id))
      if (params?.status) query.set('status', params.status)
      if (params?.entity_type) query.set('entity_type', params.entity_type)
      if (params?.sort) query.set('sort', params.sort)
      if (params?.order) query.set('order', params.order)
      if (params?.page) query.set('page', String(params.page))
      if (params?.page_size) query.set('page_size', String(params.page_size))
      return apiClient.get(`/api/wecom/sync/pending?${query}`) as Promise<ApiResponse<PendingChangeListResponse>>
    },

    getPending: async (id: number): Promise<ApiResponse<PendingChange>> => {
      return apiClient.get(`/api/wecom/sync/pending/${id}`) as Promise<ApiResponse<PendingChange>>
    },

    approvePending: async (id: number): Promise<ApiResponse<{ id: number; status: string }>> => {
      return apiClient.post(`/api/wecom/sync/pending/${id}/approve`) as Promise<ApiResponse<{ id: number; status: string }>>
    },

    rejectPending: async (id: number): Promise<ApiResponse<{ id: number; status: string }>> => {
      return apiClient.post(`/api/wecom/sync/pending/${id}/reject`) as Promise<ApiResponse<{ id: number; status: string }>>
    },

    // A staged "new member" that is really an existing local employee: reviewed (and approved) as that employee.
    linkPending: async (id: number, employeeId: number): Promise<ApiResponse<PendingChange>> => {
      return apiClient.post(`/api/wecom/sync/pending/${id}/link`, { employee_id: employeeId }) as Promise<ApiResponse<PendingChange>>
    },

    approveAllNew: async (syncRecordId: number): Promise<ApiResponse<ApproveAllNewResult>> => {
      return apiClient.post('/api/wecom/sync/pending/approve-all-new', { sync_record_id: syncRecordId }) as Promise<ApiResponse<ApproveAllNewResult>>
    },

    getDepartmentMap: async (): Promise<ApiResponse<DepartmentMapView>> => {
      return apiClient.get('/api/wecom/sync/department-map') as Promise<ApiResponse<DepartmentMapView>>
    },

    saveDepartmentMap: async (changes: DepartmentMapChange[]): Promise<ApiResponse<DepartmentMapView>> => {
      return apiClient.put('/api/wecom/sync/department-map', { changes }) as Promise<ApiResponse<DepartmentMapView>>
    },

    getDepartmentDiff: async (): Promise<ApiResponse<DepartmentDiffView>> => {
      return apiClient.get('/api/wecom/sync/department-diff') as Promise<ApiResponse<DepartmentDiffView>>
    },

    // Takes over the chosen differences: `names` take WeCom's name, `moves` go where WeCom has them (local department ids).
    applyDepartmentDiff: async (names: number[], moves: number[]): Promise<ApiResponse<DepartmentDiffResult>> => {
      return apiClient.post('/api/wecom/sync/department-diff', { names, moves }) as Promise<ApiResponse<DepartmentDiffResult>>
    },

    // What giving the employees who have no department theirs would do (writes nothing).
    previewEmployeeDepartments: async (): Promise<ApiResponse<FillSummary>> => {
      return apiClient.get('/api/wecom/sync/department-map/employees') as Promise<ApiResponse<FillSummary>>
    },

    applyEmployeeDepartments: async (): Promise<ApiResponse<FillSummary>> => {
      return apiClient.post('/api/wecom/sync/department-map/employees') as Promise<ApiResponse<FillSummary>>
    },

    // What pushing the local employees into the WeCom address book would change. Reads only.
    previewOutbound: async (): Promise<ApiResponse<OutboundPreview>> => {
      return apiClient.get('/api/wecom/sync/outbound/preview') as Promise<ApiResponse<OutboundPreview>>
    },

    // Writes the selected employees. The server recomputes the diff first; no size limit on the selection.
    applyOutbound: async (employeeIds: number[]): Promise<ApiResponse<OutboundApplyResult>> => {
      return apiClient.post('/api/wecom/sync/outbound/apply', { employee_ids: employeeIds }) as Promise<ApiResponse<OutboundApplyResult>>
    },
  },
}
