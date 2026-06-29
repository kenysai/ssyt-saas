import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export type AssetType = 'laptop' | 'desktop' | 'monitor' | 'phone' | 'tablet' | 'peripheral' | 'server' | 'other'
export type AssetStatus = 'in_stock' | 'assigned' | 'under_repair' | 'retired'
export type EventType = 'inbound' | 'assign' | 'unassign' | 'repair_start' | 'repair_end' | 'outbound'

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
  retired: '已出库',
}

export const EVENT_TYPE_LABELS: Record<EventType, string> = {
  inbound: '入库',
  assign: '分配',
  unassign: '取消分配',
  repair_start: '送修',
  repair_end: '修复',
  outbound: '出库',
}

export interface Asset {
  id: number
  name: string
  serial_number: string | null
  asset_type: AssetType
  brand: string | null
  model: string | null
  purchase_date: string | null
  purchase_price: number | null
  warranty_expiry: string | null
  status: AssetStatus
  assigned_to: number | null
  assignee_name: string | null
  notes: string | null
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
  assigned_to: number | null
  assignee_name: string | null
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
  list: (params: {
    keyword?: string
    asset_type?: string
    status?: string
    page?: number
    page_size?: number
  }) => {
    const q = new URLSearchParams()
    if (params.keyword) q.set('keyword', params.keyword)
    if (params.asset_type) q.set('asset_type', params.asset_type)
    if (params.status) q.set('status', params.status)
    if (params.page) q.set('page', String(params.page))
    if (params.page_size) q.set('page_size', String(params.page_size))
    return apiClient.get(`/api/assets?${q}`) as Promise<ApiResponse<AssetListResponse>>
  },

  getById: (id: number) =>
    apiClient.get(`/api/assets/${id}`) as Promise<ApiResponse<Asset>>,

  create: (data: {
    name: string
    serial_number?: string
    asset_type: AssetType
    brand?: string
    model?: string
    purchase_date?: string
    purchase_price?: number | null
    warranty_expiry?: string
    notes?: string
    inbound_note?: string
  }) => apiClient.post('/api/assets', data) as Promise<ApiResponse<Asset>>,

  update: (id: number, data: Partial<{
    name: string
    serial_number: string
    asset_type: AssetType
    brand: string
    model: string
    purchase_date: string
    purchase_price: number | null
    warranty_expiry: string
    notes: string
  }>) => apiClient.put(`/api/assets/${id}`, data) as Promise<ApiResponse<Asset>>,

  delete: (id: number) =>
    apiClient.delete(`/api/assets/${id}`) as Promise<ApiResponse<null>>,

  assign: (id: number, employee_id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/assign`, { employee_id, note }) as Promise<ApiResponse<Asset>>,

  unassign: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/unassign`, { note }) as Promise<ApiResponse<Asset>>,

  repairStart: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/repair-start`, { note }) as Promise<ApiResponse<Asset>>,

  repairEnd: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/repair-end`, { note }) as Promise<ApiResponse<Asset>>,

  outbound: (id: number, note?: string) =>
    apiClient.post(`/api/assets/${id}/outbound`, { note }) as Promise<ApiResponse<Asset>>,

  listEvents: (id: number) =>
    apiClient.get(`/api/assets/${id}/events`) as Promise<ApiResponse<LifecycleEvent[]>>,

  stats: () =>
    apiClient.get('/api/assets/stats') as Promise<ApiResponse<AssetStats>>,

  snapshot: (date: string) =>
    apiClient.get(`/api/assets/snapshot?date=${date}`) as Promise<ApiResponse<SnapshotAsset[]>>,
}
