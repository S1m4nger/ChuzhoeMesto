import { ApiError, request } from '../../../shared/api'
import type { CaseDraft, PhotoCategory } from '../types'

export async function uploadPhoto(item: CaseDraft, category: PhotoCategory, file: File): Promise<CaseDraft> {
  const form = new FormData()
  form.set('evidence_type', category)
  form.set('revision', String(item.revision))
  form.set('file', file)
  const result = await request<{ case: CaseDraft }>(`/cases/${item.id}/evidence`, form)
  return result.case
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
