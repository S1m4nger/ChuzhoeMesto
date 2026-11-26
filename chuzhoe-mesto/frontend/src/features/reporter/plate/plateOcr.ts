import Tesseract from 'tesseract.js'
import { findRussianPlate, isPlateSeries, plateSeriesWithUnclearRegion } from './plateFormat'

export type PlateRegion = { x: number; y: number; width: number; height: number }

export async function createPlateOcrWorker(onProgress: (status: string) => void): Promise<Tesseract.Worker> {
  onProgress('Подготавливаем OCR-движок…')
  return new Promise((resolve, reject) => {
    void Tesseract.createWorker('rus', Tesseract.OEM.LSTM_ONLY, {
      workerPath: '/ocr/worker.min.js',
      corePath: '/ocr',
      langPath: '/ocr/lang',
      workerBlobURL: false,
      logger: ({ status }) => {
        if (status === 'recognizing text') onProgress('Распознаём номер…')
        else if (status === 'loading tesseract core') onProgress('Загружаем OCR-движок…')
        else if (status.includes('language')) onProgress('Загружаем русскую модель…')
        else onProgress('Инициализируем OCR…')
      },
      // Tesseract 6 can report a language or initialization error before its worker promise settles.
      errorHandler: reject,
    }).then(resolve, reject)
  })
}

const fullImage: PlateRegion = { x: 0, y: 0, width: 1, height: 1 }
const centerBand: PlateRegion = { x: 0.02, y: 0.36, width: 0.96, height: 0.28 }
const plateCharacters = 'АВЕКМНОРСТУХABEKMHOPCTYX0123456789 '

function plateSample(image: HTMLImageElement, region: PlateRegion, boostContrast: boolean) {
  const x = Math.max(0, region.x - region.width * 0.08)
  const y = Math.max(0, region.y - region.height * 0.1)
  const width = (Math.min(1, region.x + region.width * 1.08) - x) * image.naturalWidth
  const height = (Math.min(1, region.y + region.height * 1.1) - y) * image.naturalHeight
  const scale = Math.min(2.5, (region === fullImage ? 1600 : 1120) / Math.max(width, height))
  const padding = Math.min(30, Math.max(10, Math.round(height * scale * 0.1)))
  const canvas = document.createElement('canvas')
  canvas.width = Math.ceil(width * scale) + padding * 2
  canvas.height = Math.ceil(height * scale) + padding * 2
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Canvas unavailable')
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(image, x * image.naturalWidth, y * image.naturalHeight, width, height, padding, padding, width * scale, height * scale)
  if (boostContrast) {
    const pixels = context.getImageData(0, 0, canvas.width, canvas.height)
    for (let i = 0; i < pixels.data.length; i += 4) {
      const luminance = 0.299 * pixels.data[i] + 0.587 * pixels.data[i + 1] + 0.114 * pixels.data[i + 2]
      const gray = (luminance - 128) * 1.5 + 128
      pixels.data[i] = pixels.data[i + 1] = pixels.data[i + 2] = gray
    }
    context.putImageData(pixels, 0, 0)
  }
  return canvas
}

async function readSample(worker: Tesseract.Worker, image: HTMLImageElement, region: PlateRegion, boost: boolean) {
  const sample = plateSample(image, region, boost)
  try {
    return (await worker.recognize(sample, { rotateAuto: boost }, { blocks: true })).data
  } finally {
    sample.width = sample.height = 0
  }
}

function recoverTwoRowCandidate(text: string) {
  const rows = text.trim().split(/\r?\n/).map(line => line.trim()).filter(Boolean)
  if (rows.length !== 2 && (rows.length !== 3 || rows[2] !== 'RUS')) return
  const top = rows[0]?.replace(/\s/g, '').replace(/\.$/, '')
  // On a two-row plate the three positions after the first letter are digits.
  if (!top || !/^[АВЕКМНОРСТУХABEKMHOPCTYX][\dЗ]{3}$/.test(top)) return
  const bottom = rows[1].replace(/^([АВЕКМНОРСТУХABEKMHOPCTYX]{2})\s*[|\[]\s*(?=\d)/, '$1 ')
  return findRussianPlate([top.replace(/З/g, '3'), bottom, ...rows.slice(2)].join('\n'), true)
}

function findSplitPlate(lines: Tesseract.Line[]) {
  const candidates = new Set<string>()
  for (const region of lines) {
    if (!/^\d{2,3}$/.test(region.text.trim())) continue
    for (const series of lines) {
      if (!isPlateSeries(series.text)) continue
      const a = series.bbox
      const b = region.bbox
      const regionHeight = b.y1 - b.y0
      const gap = b.x0 - a.x1
      // A divider can split OCR lines. Pair only a nearby region to the right of the series.
      if (a.y1 - a.y0 >= regionHeight && gap >= 0 && gap <= regionHeight * 1.5
        && Math.abs((a.y0 + a.y1 - b.y0 - b.y1) / 2) <= regionHeight * 0.8) {
        const candidate = findRussianPlate(`${series.text.trim()} ${region.text.trim()}`)
        if (candidate) candidates.add(candidate)
      }
    }
  }
  if (candidates.size === 1) return [...candidates][0]
}

export async function recognizeRussianPlate(
  file: File,
  onProgress: (status: string) => void,
  guide?: PlateRegion,
): Promise<{ candidate?: string; confidence: number }> {
  const url = URL.createObjectURL(file)
  try {
    const image = new Image()
    image.src = url
    await image.decode()
    const worker = await createPlateOcrWorker(onProgress)
    try {
      const { SINGLE_LINE, RAW_LINE, SPARSE_TEXT, SINGLE_BLOCK } = Tesseract.PSM
      const twoRows = guide && guide.width * image.naturalWidth < 2.5 * guide.height * image.naturalHeight
      const attempts = guide
        ? [[guide, twoRows ? SINGLE_BLOCK : SINGLE_LINE, false], [guide, twoRows ? SINGLE_BLOCK : RAW_LINE, true], [fullImage, SPARSE_TEXT, false], [fullImage, SINGLE_BLOCK, false]] as const
        : [[fullImage, SPARSE_TEXT, false], [centerBand, SINGLE_LINE, true], [fullImage, SINGLE_BLOCK, false]] as const
      let splitRegion = false
      for (const [region, mode, boost] of attempts) {
        await worker.setParameters({ tessedit_pageseg_mode: mode })
        const data = await readSample(worker, image, region, boost)
        const lines = data.blocks?.flatMap(block => block.paragraphs.flatMap(paragraph => paragraph.lines)) ?? []
        const candidate = findRussianPlate(data.text, mode === SINGLE_BLOCK)
        if (candidate) {
          const recognizedLine = lines.find(line => findRussianPlate(line.text) === candidate)
          return { candidate, confidence: Math.round(recognizedLine?.confidence ?? data.confidence) }
        }
        if (!guide && mode === SPARSE_TEXT) {
          const split = findSplitPlate(lines)
          if (split) return { candidate: split, confidence: Math.min(59, Math.round(data.confidence)) }
          splitRegion = lines.length > 1 && lines.some(line => /^\d{2,3}$/.test(line.text.trim()))
        }
        if (mode === SINGLE_BLOCK && (!guide || twoRows && region === guide)) {
          const recovered = recoverTwoRowCandidate(data.text)
          if (recovered) return { candidate: recovered, confidence: Math.min(59, Math.round(data.confidence)) }
        }
        const series = plateSeriesWithUnclearRegion(data.text)
        if (series) {
          // Retry only the unreadable region of an otherwise complete plate. Keep the same series.
          await worker.setParameters({ tessedit_char_whitelist: plateCharacters })
          const retry = await readSample(worker, image, region, boost)
          await worker.setParameters({ tessedit_char_whitelist: '' })
          const recovered = findRussianPlate(retry.text)
          if (recovered?.startsWith(series)) return { candidate: recovered, confidence: Math.min(59, Math.round(retry.confidence)) }
        }
      }
      if (splitRegion) {
        await worker.setParameters({ tessedit_pageseg_mode: SPARSE_TEXT, tessedit_char_whitelist: plateCharacters })
        const data = await readSample(worker, image, fullImage, false)
        const lines = data.blocks?.flatMap(block => block.paragraphs.flatMap(paragraph => paragraph.lines)) ?? []
        const candidate = findSplitPlate(lines)
        if (candidate) return { candidate, confidence: Math.min(59, Math.round(data.confidence)) }
      }
      return { confidence: 0 }
    } finally {
      await worker.terminate()
    }
  } finally {
    URL.revokeObjectURL(url)
  }
}
