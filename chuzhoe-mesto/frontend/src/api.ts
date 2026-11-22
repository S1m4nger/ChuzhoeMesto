export interface User {
  id: string
  email: string
  display_name: string
}

export type PhotoCategory = 'wide' | 'plate'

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

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

export async function request<T>(path: string, body?: unknown, method?: string): Promise<T> {
  const multipart = body instanceof FormData
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      method: method ?? (body === undefined ? 'GET' : 'POST'),
      credentials: 'same-origin',
      cache: 'no-store',
      headers: body === undefined || multipart ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : multipart ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'Нет связи с сервером. Проверьте подключение и попробуйте снова.')
  }
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    const message = payload?.error?.message
    throw new ApiError(response.status, typeof message === 'string' ? message : 'Не удалось выполнить запрос. Попробуйте снова.')
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

export async function uploadPhoto(item: CaseDraft, category: PhotoCategory, file: File): Promise<CaseDraft> {
  const form = new FormData()
  form.set('evidence_type', category)
  form.set('revision', String(item.revision))
  form.set('file', file)
  const result = await request<{ case: CaseDraft }>(`/cases/${item.id}/evidence`, form)
  return result.case
}

export async function requestPackage(id: string, signal: AbortSignal): Promise<Blob> {
  let response: Response
  try {
    response = await fetch(`/api/v1/cases/${encodeURIComponent(id)}/package`, {
      credentials: 'same-origin', cache: 'no-store', signal,
    })
  } catch (reason) {
    if (signal.aborted) throw reason
    throw new ApiError(0, 'Нет связи с сервером. Попробуйте скачать пакет ещё раз.')
  }
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    const message = payload?.error?.message
    throw new ApiError(response.status, typeof message === 'string' ? message : 'Не удалось скачать пакет.')
  }
  if (response.headers.get('Content-Type')?.split(';')[0] !== 'application/zip') {
    throw new ApiError(0, 'Не удалось получить ZIP. Попробуйте скачать пакет ещё раз.')
  }
  return response.blob()
}

export async function requestPreview(path: string, signal: AbortSignal): Promise<Blob> {
  // Evidence URLs must stay within the authenticated API on this origin.
  if (!/^\/api\/v1\/cases\/[a-f0-9-]+\/evidence\/[a-f0-9-]+\/preview$/.test(path)) {
    throw new ApiError(0, 'Недопустимый адрес фотографии.')
  }
  let response: Response
  try {
    response = await fetch(path, { credentials: 'same-origin', cache: 'no-store', signal })
  } catch (reason) {
    if (signal.aborted) throw reason
    throw new ApiError(0, 'Нет связи с сервером. Не удалось загрузить фото.')
  }
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    throw new ApiError(response.status, payload?.error?.message ?? 'Фотография недоступна или срок хранения истёк.')
  }
  if (response.headers.get('Content-Type')?.split(';')[0] !== 'image/jpeg') {
    throw new ApiError(0, 'Сервер вернул неподдерживаемый формат фотографии.')
  }
  return response.blob()
}
