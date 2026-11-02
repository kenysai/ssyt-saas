import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export type AssetType = 'laptop' | 'desktop' | 'monitor' | 'phone' | 'tablet' | 'peripheral' | 'server' | 'other'
export type AssetStatus = 'in_stock' | 'assigned' | 'under_repair' | 'pending_retire' | 'retired'
export type AssetOwnership = 'company' | 'didi' | 'client' | 'supplier'
export type EventType = 'inbound' | 'assign' | 'unassign' | 'repair_start' | 'repair_end' | 'retire_request' | 'outbound'
export type AssignType = 'assign' | 'borrow'
export type OutboundReason = 'retired' | 'sold' | 'donated' | 'lost' | 'transferred' | 'other'

export const ASSET_TYPE_LABELS: Record<AssetType, string> = {
  laptop: '笔记本',
  desktop: '台式机',
  monitor: '显示器',
  phone: '手机',
  tablet: '平板',
  peripheral: '外设',
  server: '服务器',
  other: '其他',
}

export const ASSET_STATUS_LABELS: Record<AssetStatus, string> = {
  in_stock: '在库',
  assigned: '已分配',
  under_repair: '维修中',
  pending_retire: '待报废',
  retired: '已出库',
}

export const EVENT_TYPE_LABELS: Record<EventType, string> = {
  inbound: '入库',
  assign: '分配',
  unassign: '取消分配',
  repair_start: '送修',
  repair_end: '修复',
  retire_request: '申请报废',
  outbound: '出库',
}

export const ASSIGN_TYPE_LABELS: Record<AssignType, string> = {
  assign: '领用',
  borrow: '借用',
}

export const OUTBOUND_REASON_LABELS: Record<OutboundReason, string> = {
  retired: '报废',
  sold: '出售',
  donated: '捐赠',
  lost: '丢失',
  transferred: '调拨',
  other: '其他',
}

export interface AssetCategory {
  id: number
  name: string
  created_at: string
}

export interface ImportAssetCategoryRow {
  name: string
}

export interface ImportAssetCategoryResultRow {
  name: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportAssetCategoryResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportAssetCategoryResultRow[]
}

export interface ImportAssetRow {
  asset_no?: string
  name: string
  serial_number?: string
  asset_type?: AssetType
  category_name?: string
  brand?: string
  model?: string
  purchase_date?: string
  purchase_price?: number
  warranty_expiry?: string
  unit?: string
  department_name?: string
  manager_employee_no?: string
  purchase_channel?: string
  workplace_name?: string
  notes?: string
}

export interface ImportAssetResultRow {
  asset_no?: string
  name: string
  serial_number?: string
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
}

export interface ImportAssetResult {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: ImportAssetResultRow[]
}

export interface Asset {
  id: number
  asset_no: string | null
  name: string
  serial_number: string | null
  asset_type: AssetType
  category_id: number | null
  category_name: string | null
  brand: string | null
  model: string | null
  purchase_date: string | null
  purchase_price: number | null
  warranty_expiry: string | null
  status: AssetStatus
  ownership: AssetOwnership
  assigned_to: number | null
  assignee_name: string | null
  holder_name: string | null
  notes: string | null
  unit: string
  quantity: number
  department_id: number | null
  department_name: string | null
  manager_id: number | null
  manager_name: string | null
  purchase_channel: string | null
  workplace_id: number | null
  workplace_name: string | null
  created_at: string
  updated_at: string
}

export interface LifecycleEvent {
  id: number
  asset_id: number
  event_type: EventType
  employee_id: number | null
  employee_name: string | null
  occurred_at: string
  note: string | null
  assign_type: AssignType | null
  borrow_due_date: string | null
  outbound_reason: OutboundReason | null
  created_by: string | null
  created_at: string
}

export interface SnapshotAsset {
  id: number
  name: string
  serial_number: string | null
  asset_type: AssetType
  brand: string | null
  model: string | null
  status: AssetStatus
  ownership: AssetOwnership
  assigned_to: number | null
  assignee_name: string | null
  holder_name: string | null
}

export interface TypeCount {
  asset_type: AssetType
  count: number
}

export interface EmployeeAssets {
  employee_id: number
  employee_name: string
  assets: string[]
}

export interface AssetStats {
  in_stock: number
  assigned: number
  under_repair: number
  pending_retire: number
  retired: number
  by_type: TypeCount[]
  by_employee: EmployeeAssets[]
}

export interface AssetListResponse {
  items: Asset[]
  total: number
  page: number
  page_size: number
}

export const assetApi = {
  listCategories: () =>
    apiClient.get('/api/assets/categories') as Promise<ApiResponse<AssetCategory[]>>,

  createCategory: (name: string) =>
    apiClient.post('/api/assets/categories', { name }) as Promise<ApiResponse<AssetCategory>>,

  updateCategory: (id: number, name: string) =>
    apiClient.put(`/api/assets/categories/${id}`, { name }) as Promise<ApiResponse<AssetCategory>>,

  deleteCategory: (id: number) =>
    apiClient.delete(`/api/assets/categories/${id}`) as Promise<ApiResponse<null>>,

  importCategories: (rows: ImportAssetCategoryRow[], overwrite: boolean) =>
    apiClient.post('/api/assets/categories/import', { rows, overwrite }) as Promise<ApiResponse<ImportAssetCategoryResult>>,

  importAssets: (rows: ImportAssetRow[], overwrite: boolean) =>
    apiClient.post('/api/assets/import', { rows, overwrite }) as Promise<ApiResponse<ImportAssetResult>>,

  list: (params: {
    keyword?: string
    asset_type?: string
    status?: string
    sort?: string
    order?: 'asc' | 'desc'
    page?: number
    page_size?: number
  }) => {
    const q = new URLSearchParams()
    if (params.keyword) q.set('keyword', params.keyword)
    if (params.asset_type) q.set('asset_type', params.asset_type)
    if (params.status) q.set('status', params.status)
    if (params.sort) q.set('sort', params.sort)
    if (params.order) q.set('order', params.order)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return apiClient.get(`/api/assets?${q}`) as Promise<ApiResponse<AssetListResponse>>
  },

  getById: (id: number) =>
    apiClient.get(`/api/assets/${id}`) as Promise<ApiResponse<Asset>>,

  create: (data: {
    asset_no?: string
    name: string
    serial_number?: string
    asset_type: AssetType
    category_id?: number | null
    brand?: string
    model?: string
    purchase_date?: string
    purchase_price?: number | null
    warranty_expiry?: string
    notes?: string
    unit?: string
    department_id?: number | null
    manager_id?: number | null
    purchase_channel?: string
    workplace_id?: number | null
  }) => apiClient.post('/api/assets', data) as Promise<ApiResponse<Asset>>,

  update: (id: number, data: Partial<{
    asset_no: string
    name: string
    serial_number: string
    asset_type: AssetType
    category_id: number | null
    brand: string
    model: string
    purchase_date: string
    purchase_price: number | null
    warranty_expiry: string
    notes: string
    unit: string
    department_id: number | null
    manager_id: number | null
    purchase_channel: string
    workplace_id: number | null
  }>) => apiClient.put(`/api/assets/${id}`, data) as Promise<ApiResponse<Asset>>,

  delete: (id: number) =>
    apiClient.delete(`/api/assets/${id}`) as Promise<ApiResponse<null>>,

  assign: (id: number, employee_id: number, note?: string, assign_type?: string, borrow_due_date?: string) =>
    apiClient.post(`/api/assets/${id}/assign`, { employee_id, note, assign_type, borrow_due_date }) as Promise<ApiResponse<Asset>>,

  unassign: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/unassign`, { note }) as Promise<ApiResponse<Asset>>,

  repairStart: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/repair-start`, { note }) as Promise<ApiResponse<Asset>>,

  repairEnd: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/repair-end`, { note }) as Promise<ApiResponse<Asset>>,

  outbound: (id: number, note?: string, outbound_reason?: string) =>
    apiClient.post(`/api/assets/${id}/outbound`, { note, outbound_reason }) as Promise<ApiResponse<Asset>>,

  listEvents: (id: number) =>
    apiClient.get(`/api/assets/${id}/events`) as Promise<ApiResponse<LifecycleEvent[]>>,

  stats: () =>
    apiClient.get('/api/assets/stats') as Promise<ApiResponse<AssetStats>>,

  snapshot: (date: string) =>
    apiClient.get(`/api/assets/snapshot?date=${date}`) as Promise<ApiResponse<SnapshotAsset[]>>,
}
