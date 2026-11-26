export type PhotoCategory = 'plate' | 'vehicle_rear' | 'wide'
export type ReportType = 'parking' | 'accessible_parking'

export interface Evidence {
  id: string
  evidence_type: PhotoCategory
  mime: string
  byte_size: number
  created_at: string
  expires_at: string
  preview_url: string
}

export interface CaseDraft {
  id: string
  report_type: ReportType
  plate_raw: string
  address_raw: string
  narrative: string
  captured_at: string
  status: string
  created_at: string
  revision: number
  latitude?: number | null
  longitude?: number | null
  evidence?: Evidence[]
}
