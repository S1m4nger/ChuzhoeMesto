import type { PhotoCategory, ReportType } from '../types'

const photoCategories = [
  {
    type: 'plate',
    title: 'Госномер крупным планом',
    label: 'Фото госномера',
    action: 'фото госномера',
    help: 'Подойдите ближе, чтобы все символы читались.',
  },
  {
    type: 'vehicle_rear',
    title: 'Задняя часть автомобиля',
    label: 'Фото задней части автомобиля',
    action: 'фото задней части автомобиля',
    help: 'Снимите автомобиль сзади. В кадре должны быть видны оба края кузова и номер.',
  },
  {
    type: 'wide',
    title: 'Общий план',
    label: 'Фото общего плана',
    action: 'общий план',
    help: 'Покажите автомобиль, место, которое он занимает, и знак «Парковка» (6.4) с табличкой «Инвалиды» (8.17). Включите разметку, если она есть.',
  },
] as const satisfies readonly { type: PhotoCategory; title: string; label: string; action: string; help: string }[]

export const parkingWideHelp = 'Покажите автомобиль, его положение и обстановку вокруг. Захватите знаки и разметку, если они относятся к ситуации.'

const parkingPhotos = [
  photoCategories[0],
  { ...photoCategories[2], help: parkingWideHelp },
]

export function photosForReport(reportType: ReportType | undefined) {
  return reportType === 'parking' ? parkingPhotos : photoCategories
}

export const isMobileDevice = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent)
  || (/Macintosh/i.test(navigator.userAgent) && navigator.maxTouchPoints > 1)
