import type { ObjectDetector } from '@mediapipe/tasks-vision'
import Tesseract from 'tesseract.js'
import { createPlateOcrWorker } from '../plate/plateOcr'
import { findRussianPlate } from '../plate/plateFormat'

type FrameBounds = { x: number; y: number; width: number; height: number }
type GuidedKind = 'plate' | 'vehicle_rear'
// All values are fractions of the saved photo dimensions.
export type Alignment = FrameBounds & { key: string }

export type CameraDetector = {
  detect: (kind: GuidedKind, frame: HTMLCanvasElement, guide: FrameBounds) => Promise<Alignment | undefined>
  close: () => void
}

function extractFrame(source: CanvasImageSource, bounds: FrameBounds, maxSide: number, maxScale = 1): HTMLCanvasElement {
  const scale = Math.min(maxScale, maxSide / Math.max(bounds.width, bounds.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bounds.width * scale))
  canvas.height = Math.max(1, Math.round(bounds.height * scale))
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Canvas unavailable')
  context.drawImage(source, bounds.x, bounds.y, bounds.width, bounds.height, 0, 0, canvas.width, canvas.height)
  return canvas
}

export function getCameraFrame(video: HTMLVideoElement): HTMLCanvasElement | undefined {
  const { videoWidth, videoHeight } = video
  const { width, height } = video.getBoundingClientRect()
  if (!videoWidth || !videoHeight || !width || !height) return

  // Match the centered object-fit: cover preview and leave the visual guide out of the image.
  const scale = Math.max(width / videoWidth, height / videoHeight)
  const visibleWidth = width / scale
  const visibleHeight = height / scale
  return extractFrame(video, {
    x: (videoWidth - visibleWidth) / 2,
    y: (videoHeight - visibleHeight) / 2,
    width: visibleWidth,
    height: visibleHeight,
  }, 1920)
}

export function getGuideBounds(
  video: HTMLVideoElement,
  guide: HTMLElement,
  frame: HTMLCanvasElement,
): FrameBounds | undefined {
  const viewport = video.getBoundingClientRect()
  const overlay = guide.getBoundingClientRect()
  const scaleX = frame.width / viewport.width
  const scaleY = frame.height / viewport.height
  const x = Math.max(0, (overlay.left - viewport.left) * scaleX)
  const y = Math.max(0, (overlay.top - viewport.top) * scaleY)
  const width = Math.min(frame.width - x, overlay.width * scaleX)
  const height = Math.min(frame.height - y, overlay.height * scaleY)
  if (width > 0 && height > 0) return { x, y, width, height }
}

export function createCameraDetector(): CameraDetector {
  let closed = false
  let workerPromise: ReturnType<typeof createPlateOcrWorker> | undefined
  let vehiclePromise: Promise<ObjectDetector> | undefined

  async function recognizePlate(
    frame: HTMLCanvasElement,
    region: FrameBounds,
  ): Promise<Alignment | undefined> {
    const sample = extractFrame(frame, region, 640, 2)
    workerPromise ??= createPlateOcrWorker(() => {}).then(async worker => {
      try {
        await worker.setParameters({ tessedit_pageseg_mode: Tesseract.PSM.SINGLE_LINE })
        return worker
      } catch (error) {
        await worker.terminate()
        throw error
      }
    })
    const worker = await workerPromise
    if (closed) return

    const { data } = await worker.recognize(sample, {}, { blocks: true })
    const lines = data.blocks?.flatMap(block => block.paragraphs.flatMap(paragraph => paragraph.lines)) ?? []
    for (const line of lines) {
      const key = findRussianPlate(line.text)
      const { x0, x1, y0, y1 } = line.bbox
      const width = (x1 - x0) / sample.width
      const height = (y1 - y0) / sample.height
      if (key && line.confidence >= 63 && width >= 0.43 && height >= 0.12
        && x0 >= sample.width * 0.02 && x1 <= sample.width * 0.98
        && y0 >= sample.height * 0.03 && y1 <= sample.height * 0.97) {
        return {
          key,
          x: x0 / sample.width,
          y: y0 / sample.height,
          width,
          height,
        }
      }
    }
  }

  return {
    async detect(kind, frame, guide) {
      if (kind === 'plate') return recognizePlate(frame, guide)

      vehiclePromise ??= createVehicleDetector()
      const vehicleDetector = await vehiclePromise
      if (closed) return
      const visible = { x: 0, y: 0, width: frame.width, height: frame.height }
      const sample = extractFrame(frame, visible, 640)
      for (const detection of vehicleDetector.detect(sample).detections) {
        const bounds = detection.boundingBox
        if (!bounds) continue
        const x = bounds.originX * frame.width / sample.width
        const y = bounds.originY * frame.height / sample.height
        const width = bounds.width * frame.width / sample.width
        const height = bounds.height * frame.height / sample.height
        if (!isVehicleAligned({ x, y, width, height }, guide)) continue
        if (!hasRearLights(frame, { x, y, width, height })) continue

        return {
          key: detection.categories[0]?.categoryName ?? 'vehicle',
          x: (x - guide.x) / guide.width,
          y: (y - guide.y) / guide.height,
          width: width / guide.width,
          height: height / guide.height,
        }
      }
    },
    close() {
      closed = true
      void workerPromise?.then(worker => worker.terminate()).catch(() => {})
      void vehiclePromise?.then(vehicle => vehicle.close()).catch(() => {})
    },
  }
}

async function createVehicleDetector(): Promise<ObjectDetector> {
  const { FilesetResolver, ObjectDetector: Detector } = await import('@mediapipe/tasks-vision')
  const wasm = await FilesetResolver.forVisionTasks('/ocr/vision')
  return Detector.createFromOptions(wasm, {
    baseOptions: { modelAssetPath: '/vision/efficientdet-lite0.tflite', delegate: 'CPU' },
    categoryAllowlist: ['car', 'truck', 'bus'],
    runningMode: 'IMAGE',
    scoreThreshold: 0.5,
    maxResults: 4,
  })
}

function isVehicleAligned(vehicle: FrameBounds, guide: FrameBounds): boolean {
  // The rear of a vehicle should fill much of the guide and be visible end to end.
  return vehicle.width >= guide.width * 0.52
    && vehicle.height >= guide.height * 0.40
    && vehicle.x >= guide.x
    && vehicle.y >= guide.y
    && vehicle.x + vehicle.width <= guide.x + guide.width
    && vehicle.y + vehicle.height <= guide.y + guide.height
    && Math.abs(vehicle.x + vehicle.width / 2 - (guide.x + guide.width / 2)) <= guide.width * 0.12
    && Math.abs(vehicle.y + vehicle.height / 2 - (guide.y + guide.height / 2)) <= guide.height * 0.16
}

function hasRearLights(frame: HTMLCanvasElement, vehicle: FrameBounds): boolean {
  // COCO locates vehicles without identifying their facing direction. Look for
  // two red lamps at a similar height with a less saturated area between them.
  const sample = extractFrame(frame, vehicle, 96)
  const { width, height } = sample
  const context = sample.getContext('2d')
  if (!context) return false
  const { data: pixels } = context.getImageData(0, 0, width, height)

  function redFraction(left: number, right: number, top: number, bottom: number): number {
    const x0 = Math.floor(left * width)
    const x1 = Math.ceil(right * width)
    const y0 = Math.floor(top * height)
    const y1 = Math.ceil(bottom * height)
    let redCount = 0
    for (let y = y0; y < y1; y++) {
      for (let x = x0; x < x1; x++) {
        const i = (y * width + x) * 4
        const red = pixels[i]
        const nextChannel = Math.max(pixels[i + 1], pixels[i + 2])
        if (red >= 55 && red - nextChannel >= 24 && red >= nextChannel * 1.3) redCount++
      }
    }
    return redCount / ((x1 - x0) * (y1 - y0))
  }

  for (const top of [0.17, 0.26, 0.35, 0.44, 0.53, 0.62, 0.71]) {
    const bottom = top + 0.14
    const left = redFraction(0.05, 0.30, top, bottom)
    const right = redFraction(0.70, 0.95, top, bottom)
    const middle = redFraction(0.37, 0.63, top, bottom)
    if (Math.min(left, right) >= Math.max(0.045, middle + 0.035)) return true
  }
  return false
}
