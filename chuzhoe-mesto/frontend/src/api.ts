export interface User {
  id: string
  email: string
  display_name: string
}

export interface CaseDraft {
  id: string
  plate_raw: string
  address_raw: string
  narrative: string
  captured_at: string
  status: string
  created_at: string
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

export async function request<T>(path: string, body?: unknown, method?: string): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      method: method ?? (body === undefined ? 'GET' : 'POST'),
      credentials: 'same-origin',
      cache: 'no-store',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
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
