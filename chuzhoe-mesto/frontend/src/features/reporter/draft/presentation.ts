import type { ReportType } from '../types'

export const reportTypeLabels: Record<ReportType, string> = {
  parking: 'Обычная парковка',
  accessible_parking: 'Место для людей с инвалидностью',
}

export function caseStatus(status: string) {
  switch (status) {
    case 'draft': return 'Черновик'
    case 'ready': return 'Пакет готов'
    case 'submitted_by_user': return 'Отправка отмечена'
    case 'external_response_recorded': return 'Получение ответа отмечено'
    case 'archived': return 'В архиве'
    default: return 'Статус недоступен'
  }
}

export function reportLabel(type?: ReportType) {
  return reportTypeLabels[type ?? 'accessible_parking']
}

export function formatTime(value: string) {
  return new Date(value).toLocaleString('ru-RU', { dateStyle: 'medium', timeStyle: 'short' })
}
