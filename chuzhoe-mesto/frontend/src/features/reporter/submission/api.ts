import { ApiError } from '../../../shared/api'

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
