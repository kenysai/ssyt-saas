import { apiClient } from '@/api/client'
import type { ApiResponse, PaginatedResponse } from '@/api/types'

// Types
export interface Client {
  id: number
  name: string
  short_name?: string
  industry?: string
  contact_person?: string
  contact_email?: string
  contact_phone?: string
  address?: string
  notes?: string
  status: string
  created_at: string
  updated_at: string
}

export interface Project {
  id: number
  client_id: number
  name: string
  code?: string
  description?: string
  status: string
  phase?: string
  owner_id?: number
  project_manager_id?: number
  bu_id?: number
  start_date?: string
  end_date?: string
  estimated_end_date?: string
  contract_amount?: number
  billing_type?: string
  billing_frequency?: string
  notes?: string
  client_owner_name?: string
  client_owner_phone?: string
  member_count?: number
  /** The saved customer entity this project is invoiced to; invoices it issues are made out to it by default. */
  invoice_party?: InvoicePartyOption | null
  created_at: string
  updated_at: string
  client?: Client
  owner?: {
    id: number
    name: string
    employee_no: string
  }
  project_manager?: {
    id: number
    name: string
    employee_no: string
  }
  bu?: {
    id: number
    name: string
  }
}

/** A saved customer entity (one name and one address), picked to be invoiced to. */
export interface InvoicePartyOption {
  id: number
  name: string
  address: string
  note: string
  use_count: number
}

/** A customer entity typed into the project form; saved to the shared list when the project is saved. */
export interface InvoicePartyInput {
  name: string
  address: string
  note: string
}

export interface ProjectStatusLog {
  id: number
  project_id: number
  old_status?: string
  new_status: string
  reason?: string
  changed_by?: string
  changed_at: string
}

export interface ProjectAttachment {
  id: number
  project_id: number
  name: string
  file_type?: string
  file_path?: string
  file_size?: number
  description?: string
  uploaded_by?: string
  uploaded_at: string
}

export interface CreateClientRequest {
  name: string
  short_name?: string
  industry?: string
  contact_person?: string
  contact_email?: string
  contact_phone?: string
  address?: string
  notes?: string
}

export interface UpdateClientRequest {
  name?: string
  short_name?: string
  industry?: string
  contact_person?: string
  contact_email?: string
  contact_phone?: string
  address?: string
  notes?: string
  status?: string
}

export interface CreateProjectRequest {
  client_id: number
  name: string
  code?: string
  description?: string
  phase?: string
  owner_id?: number
  project_manager_id?: number
  bu_id?: number
  start_date?: string
  end_date?: string
  estimated_end_date?: string
  contract_amount?: number
  billing_type?: string
  billing_frequency?: string
  notes?: string
  client_owner_name?: string
  client_owner_phone?: string
  /** The saved entity to invoice to; takes precedence over invoice_party_id. */
  invoice_party_id?: number
  /** A new entity typed in the form; saved to the shared list first. */
  invoice_party?: InvoicePartyInput
}

export interface UpdateProjectRequest {
  name?: string
  code?: string
  description?: string
  phase?: string
  /** 0 clears the owner; omitted leaves it unchanged. */
  owner_id?: number
  /** 0 clears the project manager; omitted leaves it unchanged. */
  project_manager_id?: number
  /** 0 clears the BU; omitted leaves it unchanged. */
  bu_id?: number
  start_date?: string
  end_date?: string
  estimated_end_date?: string
  contract_amount?: number
  billing_type?: string
  billing_frequency?: string
  notes?: string
  /** Empty string clears; omitted leaves unchanged. */
  client_owner_name?: string
  client_owner_phone?: string
  /** 0 clears; omitted leaves unchanged; takes effect only when invoice_party is not sent. */
  invoice_party_id?: number
  /** A new entity typed in the form; saved to the shared list first and replaces the current one. */
  invoice_party?: InvoicePartyInput
}

export interface ChangeProjectStatusRequest {
  status: string
  reason?: string
}

export interface ImportClientRow {
  name: string
  short_name?: string
  industry?: string
  contact_person?: string
  contact_email?: string
  contact_phone?: string
  address?: string
  notes?: string
}

export interface ImportClientResultRow {
  name: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportClientResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportClientResultRow[]
}

export interface ImportProjectRow {
  client_name: string
  name: string
  code?: string
  description?: string
  phase?: string
  owner_employee_no?: string
  project_manager_employee_no?: string
  bu_name?: string
  client_owner_name?: string
  client_owner_phone?: string
  start_date?: string
  end_date?: string
  estimated_end_date?: string
  contract_amount?: number
  billing_type?: string
  billing_frequency?: string
  notes?: string
}

export interface ImportProjectResultRow {
  name: string
  code?: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportProjectResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportProjectResultRow[]
}

// Client API
export const clientApi = {
  list: async (params?: {
    name?: string
    status?: string
    sort?: string
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Client>>> => {
    const query = new URLSearchParams()
    if (params?.name) query.set('name', params.name)
    if (params?.status) query.set('status', params.status)
    if (params?.sort) query.set('sort', params.sort)
    if (params?.order) query.set('order', params.order)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/clients?${query}`) as Promise<ApiResponse<PaginatedResponse<Client>>>
  },

  get: async (id: number): Promise<ApiResponse<Client>> => {
    return apiClient.get(`/api/clients/${id}`) as Promise<ApiResponse<Client>>
  },

  create: async (data: CreateClientRequest): Promise<ApiResponse<Client>> => {
    return apiClient.post('/api/clients', data) as Promise<ApiResponse<Client>>
  },

  update: async (id: number, data: UpdateClientRequest): Promise<ApiResponse<Client>> => {
    return apiClient.put(`/api/clients/${id}`, data) as Promise<ApiResponse<Client>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/clients/${id}`) as Promise<ApiResponse<null>>
  },

  import: async (rows: ImportClientRow[], overwrite: boolean): Promise<ApiResponse<ImportClientResult>> => {
    return apiClient.post('/api/clients/import', { rows, overwrite }) as Promise<ApiResponse<ImportClientResult>>
  },
}

// Project API
// The little a project picker needs; open to the pages that only let someone choose a project.
export interface ProjectOption {
  id: number
  name: string
  code?: string | null
  status: string
  client_id: number
  client_name: string
  client_short_name?: string
}

export const projectApi = {
  options: async (params?: { name?: string; status?: string; limit?: number }): Promise<ApiResponse<ProjectOption[]>> => {
    return apiClient.get('/api/projects/options', { params }) as Promise<ApiResponse<ProjectOption[]>>
  },

  // The entities a project may be invoiced to: the saved customers already used by a project the caller can see.
  invoiceParties: async (params?: { keyword?: string; limit?: number }): Promise<ApiResponse<InvoicePartyOption[]>> => {
    return apiClient.get('/api/projects/invoice-parties', { params }) as Promise<ApiResponse<InvoicePartyOption[]>>
  },

  list: async (params?: {
    name?: string
    client_id?: number
    status?: string
    owner_id?: number
    project_manager_id?: number
    bu_id?: number
    // Only the projects the signed-in employee runs or is still staffed on.
    mine?: boolean
    sort?: string
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PaginatedResponse<Project>>> => {
    const query = new URLSearchParams()
    if (params?.name) query.set('name', params.name)
    if (params?.client_id) query.set('client_id', String(params.client_id))
    if (params?.status) query.set('status', params.status)
    if (params?.owner_id) query.set('owner_id', String(params.owner_id))
    if (params?.project_manager_id) query.set('project_manager_id', String(params.project_manager_id))
    if (params?.bu_id) query.set('bu_id', String(params.bu_id))
    if (params?.mine) query.set('mine', '1')
    if (params?.sort) query.set('sort', params.sort)
    if (params?.order) query.set('order', params.order)
    if (params?.page) query.set('page', String(params.page))
    if (params?.page_size) query.set('page_size', String(params.page_size))
    return apiClient.get(`/api/projects?${query}`) as Promise<ApiResponse<PaginatedResponse<Project>>>
  },

  get: async (id: number): Promise<ApiResponse<Project>> => {
    return apiClient.get(`/api/projects/${id}`) as Promise<ApiResponse<Project>>
  },

  create: async (data: CreateProjectRequest): Promise<ApiResponse<Project>> => {
    return apiClient.post('/api/projects', data) as Promise<ApiResponse<Project>>
  },

  update: async (id: number, data: UpdateProjectRequest): Promise<ApiResponse<Project>> => {
    return apiClient.put(`/api/projects/${id}`, data) as Promise<ApiResponse<Project>>
  },

  delete: async (id: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/projects/${id}`) as Promise<ApiResponse<null>>
  },

  changeStatus: async (id: number, data: ChangeProjectStatusRequest): Promise<ApiResponse<null>> => {
    return apiClient.put(`/api/projects/${id}/status`, data) as Promise<ApiResponse<null>>
  },

  getStatusLogs: async (id: number): Promise<ApiResponse<ProjectStatusLog[]>> => {
    return apiClient.get(`/api/projects/${id}/status-logs`) as Promise<ApiResponse<ProjectStatusLog[]>>
  },

  getAttachments: async (id: number): Promise<ApiResponse<ProjectAttachment[]>> => {
    return apiClient.get(`/api/projects/${id}/attachments`) as Promise<ApiResponse<ProjectAttachment[]>>
  },

  addAttachment: async (projectId: number, data: FormData): Promise<ApiResponse<ProjectAttachment>> => {
    return apiClient.post(`/api/projects/${projectId}/attachments`, data) as Promise<ApiResponse<ProjectAttachment>>
  },

  deleteAttachment: async (projectId: number, attachmentId: number): Promise<ApiResponse<null>> => {
    return apiClient.delete(`/api/projects/${projectId}/attachments/${attachmentId}`) as Promise<ApiResponse<null>>
  },

  import: async (rows: ImportProjectRow[], overwrite: boolean): Promise<ApiResponse<ImportProjectResult>> => {
    return apiClient.post('/api/projects/import', { rows, overwrite }) as Promise<ApiResponse<ImportProjectResult>>
  },
}
