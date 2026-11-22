import Tesseract from 'tesseract.js'

const cyrillicToLatin: Record<string, string> = {
  А: 'A', В: 'B', Е: 'E', К: 'K', М: 'M', Н: 'H', О: 'O', Р: 'P', С: 'C', Т: 'T', У: 'Y', Х: 'X',
}
const latinToCyrillic: Record<string, string> = {
  A: 'А', B: 'В', E: 'Е', K: 'К', M: 'М', H: 'Н', O: 'О', P: 'Р', C: 'С', T: 'Т', Y: 'У', X: 'Х',
}
const russianPlate = /[АВЕКМНОРСТУХ]\d{3}[АВЕКМНОРСТУХ]{2}\d{2,3}/g

export function normalizeRussianPlate(value: string): string {
  return [...value.toLocaleUpperCase('ru-RU')]
    .map(character => latinToCyrillic[character] ?? character)
    .join('')
    .replace(/[^А-Я0-9]/g, '')
}

function findRussianPlate(text: string): string | undefined {
  const compatible = [...text.toLocaleUpperCase('ru-RU')]
    .map(character => cyrillicToLatin[character] ?? character)
    .join('')
    .replace(/[^A-Z0-9]/g, '')
  const match = compatible.match(/[ABEKMHOPCTYX]\d{3}[ABEKMHOPCTYX]{2}\d{2,3}/)
  return match
    ? [...match[0]].map(character => latinToCyrillic[character] ?? character).join('')
    : undefined
}

export async function recognizeRussianPlate(
  file: File,
  onProgress: (status: string) => void,
): Promise<{ candidate?: string; confidence: number; text: string }> {
  onProgress('Подготавливаем OCR-движок…')
  const worker = await Tesseract.createWorker('rus', Tesseract.OEM.LSTM_ONLY, {
    workerPath: '/ocr/worker.min.js',
    corePath: '/ocr',
    langPath: '/ocr/lang',
    workerBlobURL: false,
    logger: message => {
      const status = message.status
      if (status === 'recognizing text') onProgress('Распознаём номер…')
      else if (status === 'loading tesseract core') onProgress('Загружаем OCR-движок…')
      else if (status.includes('language')) onProgress('Загружаем русскую модель…')
      else onProgress('Инициализируем OCR…')
    },
    errorHandler: error => onProgress(`Ошибка OCR: ${String(error)}`),
  })
  try {
    onProgress('Настраиваем OCR…')
    await worker.setParameters({ tessedit_char_whitelist: 'АВЕКМНОРСТУХABEKMHOPCTYX0123456789' })
    onProgress('Распознаём номер…')
    const { data } = await worker.recognize(file)
    return {
      candidate: findRussianPlate(data.text),
      confidence: Math.round(data.confidence),
      text: data.text,
    }
  } finally {
    await worker.terminate()
  }
}
