<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { ReportType } from '../types'
import { createCameraDetector, getCameraFrame, getGuideBounds } from './cameraDetection'
import type { Alignment, CameraDetector } from './cameraDetection'
import type { PlateRegion } from '../plate/plateOcr'
import { parkingWideHelp, photosForReport } from '../evidence/photoCategories'

const allSteps = [
  {
    kind: 'plate',
    title: 'Госномер',
    instruction: 'Поместите в рамку весь номер вместе с кодом региона. Удерживайте телефон ровно.',
  },
  {
    kind: 'vehicle_rear',
    title: 'Задняя часть автомобиля',
    instruction: 'Отойдите и поместите в рамку всю заднюю часть автомобиля, включая фонари.',
  },
  {
    kind: 'wide',
    title: 'Общий план',
    instruction: 'Снимите автомобиль и знак «Парковка» (6.4) с табличкой «Инвалиды» (8.17) в одном кадре. Захватите границы места и разметку, если она есть.',
  },
] as const
type PhotoKind = (typeof allSteps)[number]['kind']

const props = defineProps<{ category?: PhotoKind; reportType: ReportType }>()
const emit = defineEmits<{ capture: [photos: Partial<Record<PhotoKind, File>>, plateRegion?: PlateRegion]; cancel: [] }>()
const dialog = ref<HTMLDialogElement>()
const video = ref<HTMLVideoElement>()
const guide = ref<HTMLDivElement>()
const twoRowPlate = ref(false)
const wideConfirmation = ref<HTMLInputElement>()
const wideConfirmed = ref(false)
const stepIndex = ref(0)
const steps = computed(() => {
  if (props.category) return allSteps.filter(({ kind }) => kind === props.category)
  const allowed = photosForReport(props.reportType)
  return allSteps.filter(({ kind }) => allowed.some(({ type }) => type === kind))
})
const step = computed(() => steps.value[stepIndex.value])
const lastStep = computed(() => stepIndex.value === steps.value.length - 1)
const ready = ref(false)
const opening = ref(false)
const saving = ref(false)
const cameraError = ref('')
const captureError = ref('')
const autoStatus = ref('')
const aligned = ref(false)
const previewUrl = ref('')
const instruction = computed(() => {
  if (previewUrl.value) {
    return step.value.kind === 'wide'
      ? 'Проверьте, видно ли, какое место занимает автомобиль.'
      : 'Проверьте, хорошо ли видно нужные детали.'
  }
  if (step.value.kind === 'plate' && twoRowPlate.value) {
    return 'Поместите в рамку обе строки номера и код региона. Нажмите «Сделать фото».'
  }
  if (step.value.kind === 'wide' && props.reportType === 'parking') return parkingWideHelp
  return step.value.instruction
})
const confirmed: Partial<Record<PhotoKind, File>> = {}
let pending: File | undefined
let pendingPlateRegion: PlateRegion | undefined
let confirmedPlateRegion: PlateRegion | undefined
let stream: MediaStream | undefined
let detector: CameraDetector | undefined
let timer: number | undefined
let epoch = 0
let previousAlignment: Alignment | undefined
let disposed = false
let lastVideoTime: number | undefined
let analyzing = false

function clearAnalysis() {
  window.clearTimeout(timer)
  timer = undefined
  epoch++
  aligned.value = false
  previousAlignment = undefined
  lastVideoTime = undefined
}

function closeStream() {
  ready.value = false
  clearAnalysis()
  stream?.getTracks().forEach(track => track.stop())
  stream = undefined
  if (video.value) video.value.srcObject = null
}

async function openCamera() {
  if (opening.value || disposed) return
  closeStream()
  cameraError.value = ''
  if (!navigator.mediaDevices?.getUserMedia) {
    cameraError.value = 'Камера доступна при подключении через HTTPS или localhost.'
    return
  }

  opening.value = true
  try {
    const source = await navigator.mediaDevices.getUserMedia({
      audio: false,
      video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
    })
    if (disposed || !video.value) {
      source.getTracks().forEach(track => track.stop())
      return
    }
    stream = source
    source.getVideoTracks().forEach(track => track.addEventListener('ended', onCameraEnded, { once: true }))
    video.value.srcObject = source
    await video.value.play()
    if (disposed) return
    ready.value = true
    startAnalysis()
  } catch (error) {
    if (disposed) return
    closeStream()
    cameraError.value = error instanceof DOMException && error.name === 'NotAllowedError'
      ? 'Доступ к камере не разрешён.'
      : 'Не удалось открыть камеру. Проверьте, доступна ли она в браузере.'
  } finally {
    opening.value = false
  }
}

function onCameraEnded() {
  closeStream()
  cameraError.value = 'Камера отключилась. Откройте её снова, чтобы продолжить.'
}

function startAnalysis() {
  clearAnalysis()
  autoStatus.value = ''
  if (!ready.value || disposed || document.hidden || pending || step.value.kind === 'wide'
    || (step.value.kind === 'plate' && twoRowPlate.value)) return
  const session = epoch
  detector ??= createCameraDetector()
  autoStatus.value = 'Подготавливаем автосъёмку…'
  timer = window.setTimeout(() => { void checkAlignment(session) }, 100)
}

function togglePlateLayout() {
  twoRowPlate.value = !twoRowPlate.value
  startAnalysis()
}

async function checkAlignment(session: number) {
  const player = video.value
  const overlay = guide.value
  const activeDetector = detector
  const kind = step.value.kind
  if (epoch !== session || !player || !overlay || !activeDetector || kind === 'wide') return
  if (analyzing || player.readyState < HTMLMediaElement.HAVE_CURRENT_DATA || player.currentTime === lastVideoTime) {
    timer = window.setTimeout(() => { void checkAlignment(session) }, 250)
    return
  }
  lastVideoTime = player.currentTime
  analyzing = true

  try {
    const frame = getCameraFrame(player)
    const bounds = frame && getGuideBounds(player, overlay, frame)
    if (frame && bounds) {
      const result = await activeDetector.detect(kind, frame, bounds)
      if (epoch !== session || disposed) return

      aligned.value = Boolean(result)
      autoStatus.value = result ? 'Удерживайте телефон ровно…' : 'Снимок будет сделан автоматически.'
      if (result && previousAlignment?.key === result.key
        && Math.abs(previousAlignment.x - result.x) <= 0.07
        && Math.abs(previousAlignment.y - result.y) <= 0.07
        && Math.abs(previousAlignment.width - result.width) <= 0.12) {
        await takePhoto(frame, bounds)
        if (!pending && ready.value) startAnalysis()
        return
      }
      previousAlignment = result
    }
  } catch {
    if (epoch !== session || disposed) return
    aligned.value = false
    autoStatus.value = 'Автосъёмка недоступна. Нажмите «Сделать фото».'
    return
  } finally {
    analyzing = false
  }
  if (epoch === session) timer = window.setTimeout(() => { void checkAlignment(session) }, 350)
}

function discardPreview() {
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
  previewUrl.value = ''
  wideConfirmed.value = false
  pending = undefined
  pendingPlateRegion = undefined
}

async function takePhoto(frame: HTMLCanvasElement, bounds?: ReturnType<typeof getGuideBounds>) {
  if (!ready.value || saving.value || pending) return
  clearAnalysis()
  saving.value = true
  captureError.value = ''
  const kind = step.value.kind
  try {
    const blob = await new Promise<Blob | null>(resolve => frame.toBlob(resolve, 'image/jpeg', 0.9))
    if (disposed) return
    if (!blob || !blob.size || blob.size > 8 * 1024 * 1024) {
      captureError.value = 'Не удалось сохранить снимок. Сделайте фото ещё раз.'
      return
    }
    pending = new File([blob], `${kind}.jpg`, { type: 'image/jpeg' })
    pendingPlateRegion = kind === 'plate' && bounds ? {
      x: bounds.x / frame.width,
      y: bounds.y / frame.height,
      width: bounds.width / frame.width,
      height: bounds.height / frame.height,
    } : undefined
    previewUrl.value = URL.createObjectURL(pending)
    await nextTick()
    if (kind === 'wide') wideConfirmation.value?.focus()
    else dialog.value?.querySelector<HTMLButtonElement>('.camera-actions .primary')?.focus()
  } catch {
    if (!disposed) captureError.value = 'Не удалось сохранить снимок. Сделайте фото ещё раз.'
  } finally {
    saving.value = false
  }
}

async function takeManualPhoto() {
  try {
    const player = video.value
    const frame = player && getCameraFrame(player)
    if (player && frame) {
      const bounds = step.value.kind === 'plate' && guide.value
        ? getGuideBounds(player, guide.value, frame)
        : undefined
      await takePhoto(frame, bounds)
    }
  } catch {
    captureError.value = 'Не удалось получить изображение с камеры.'
  }
  if (!pending && ready.value) startAnalysis()
}

async function resumePreview() {
  discardPreview()
  await nextTick()
  startAnalysis()
  dialog.value?.querySelector<HTMLButtonElement>('.camera-actions .primary')?.focus()
}

async function confirmPhoto() {
  if (!pending || (step.value.kind === 'wide' && !wideConfirmed.value)) return
  confirmed[step.value.kind] = pending
  if (step.value.kind === 'plate') confirmedPlateRegion = pendingPlateRegion
  detector?.close()
  detector = undefined
  if (lastStep.value) {
    closeStream()
    emit('capture', confirmed, confirmedPlateRegion)
    return
  }
  stepIndex.value++
  await resumePreview()
}

function onVisibilityChange() {
  if (document.hidden) clearAnalysis()
  else startAnalysis()
}

onMounted(() => {
  dialog.value?.showModal()
  document.addEventListener('visibilitychange', onVisibilityChange)
  void openCamera()
})

onBeforeUnmount(() => {
  disposed = true
  document.removeEventListener('visibilitychange', onVisibilityChange)
  closeStream()
  detector?.close()
  discardPreview()
})
</script>

<template>
  <dialog ref="dialog" class="camera-dialog" aria-labelledby="camera-title" @cancel.prevent="emit('cancel')">
    <div class="camera-layout">
      <header class="camera-header">
        <div>
          <p class="camera-step">Кадр {{ stepIndex + 1 }} из {{ steps.length }}</p>
          <h2 id="camera-title">{{ step.title }}</h2>
        </div>
        <button type="button" class="secondary" @click="emit('cancel')">Закрыть камеру</button>
      </header>

      <div class="camera-stage">
        <video ref="video" autoplay muted playsinline aria-label="Изображение с камеры" aria-describedby="camera-instruction"></video>
        <img v-if="previewUrl" :src="previewUrl" :alt="step.title" />
        <div v-else-if="ready && step.kind === 'wide'" class="camera-guide-wide" aria-hidden="true"></div>
        <div
          v-else-if="ready && step.kind !== 'wide'"
          ref="guide"
          class="camera-guide"
          :class="['camera-guide-' + step.kind, {
            'camera-guide-plate-two-row': step.kind === 'plate' && twoRowPlate,
            'camera-guide-aligned': aligned,
          }]"
          aria-hidden="true"
        ></div>
      </div>

      <div class="camera-footer">
        <p id="camera-instruction">{{ instruction }}</p>
        <label v-if="previewUrl && step.kind === 'wide'" class="camera-confirm">
          <input ref="wideConfirmation" v-model="wideConfirmed" type="checkbox" />
          {{ reportType === 'parking'
            ? 'На фото видны автомобиль, его положение и обстановка вокруг.'
            : 'На фото видны машина и знак парковки для людей с инвалидностью.' }}
        </label>
        <p v-if="cameraError || captureError" role="alert">{{ cameraError || captureError }}</p>
        <p v-else-if="opening" class="camera-status" role="status">Открываем камеру…</p>
        <p v-else-if="ready && !previewUrl && autoStatus" class="camera-status" role="status">{{ autoStatus }}</p>
        <div class="camera-actions">
          <template v-if="previewUrl">
            <button type="button" class="secondary" @click="resumePreview">Переснять</button>
            <button type="button" class="primary" :disabled="step.kind === 'wide' && !wideConfirmed" @click="confirmPhoto">
              {{ lastStep ? 'Использовать фото' : 'Дальше' }}
            </button>
          </template>
          <button v-else-if="cameraError" type="button" class="primary" @click="openCamera">Повторить</button>
          <template v-else>
            <button
              v-if="ready && step.kind === 'plate'"
              type="button"
              class="secondary plate-layout-toggle"
              :aria-pressed="twoRowPlate"
              :disabled="saving"
              @click="togglePlateLayout"
            >Двухстрочный номер</button>
            <button type="button" class="primary" :disabled="!ready || saving" @click="takeManualPhoto">
              Сделать фото
            </button>
          </template>
        </div>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.camera-dialog {
  width: min(100%, 38rem);
  max-width: 100%;
  max-height: 100%;
  padding: 0;
  border: 0;
  border-radius: 16px;
  background: #102725;
  color: #fff;
}

.camera-dialog::backdrop { background: #071b1bd9; }

.camera-layout {
  display: grid;
  grid-template-rows: auto minmax(9rem, 1fr) auto;
  height: min(90dvh, 48rem);
}

.camera-header,
.camera-footer { padding: 1rem; }

.camera-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: .75rem;
  padding-top: max(1rem, env(safe-area-inset-top));
}

.camera-header h2 { margin: 0; }
.camera-header button { flex-shrink: 0; padding: .6rem .7rem; }
.camera-step { margin: 0 0 .25rem; font-size: .875rem; color: #c7ddd3; }

.camera-stage {
  position: relative;
  overflow: hidden;
  background: #071211;
}

.camera-stage video,
.camera-stage img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.camera-stage img { position: absolute; inset: 0; object-fit: contain; background: #071211; }

.camera-guide {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  width: 86%;
  border: 3px solid #fff;
  box-shadow: 0 0 0 200vmax #0712116b;
  pointer-events: none;
}

.camera-guide-plate { max-height: 42%; aspect-ratio: 4.4; border-radius: .5rem; }
.camera-guide-plate-two-row { width: 65%; max-height: 84%; aspect-ratio: 290 / 170; }
.camera-guide-vehicle_rear { max-height: 84%; aspect-ratio: 1.48; border-radius: 25% 25% 12% 12% / 42% 42% 15% 15%; }
.camera-guide-aligned { border-color: #99f2b7; }
.camera-guide-wide {
  position: absolute;
  inset: 6%;
  border: 2px dashed #fff;
  border-radius: .6rem;
  box-shadow: 0 0 0 200vmax #07121148;
  pointer-events: none;
}
.camera-footer { padding-bottom: max(1rem, env(safe-area-inset-bottom)); }
.camera-footer p { margin: 0 0 .5rem; }
.camera-status { font-size: .875rem; color: #c7ddd3; }
.camera-confirm {
  display: flex;
  align-items: center;
  gap: .6rem;
  min-height: 44px;
  margin: 0 0 .5rem;
}
.camera-confirm input { flex: none; width: 1.125rem; height: 1.125rem; margin: 0; accent-color: #99f2b7; }
.camera-actions { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: .65rem; }
.camera-actions button { min-height: 44px; }
.plate-layout-toggle[aria-pressed="true"] { border-color: #99f2b7; box-shadow: inset 0 0 0 1px #99f2b7; }
.camera-actions .primary { background: #d5f3e5; color: #14382d; }
.camera-dialog :is(button, input):focus-visible { outline: 2px solid #f8c983; outline-offset: 2px; }

@media (max-width: 600px) {
  .camera-dialog { width: 100%; margin: 0; border-radius: 0; }
  .camera-layout { height: 100dvh; }
}

@media (max-height: 480px) and (orientation: landscape) {
  .camera-layout { height: 100dvh; min-height: 15rem; grid-template-rows: auto minmax(5rem, 1fr) auto; }
  .camera-header, .camera-footer { padding-block: .5rem; }
  .camera-guide { width: 55%; }
  .camera-guide-plate-two-row { width: auto; height: 76%; max-width: 80%; }
}
</style>
