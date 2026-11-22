<script setup lang="ts">
import { ref } from 'vue'
import { normalizeRussianPlate, recognizeRussianPlate } from './plateOcr'

const props = withDefaults(defineProps<{
  label: string
  cameraLabel: string
  inputId: string
  file: File | null
  plateRecognition?: boolean
  plateValue?: string
}>(), { plateRecognition: false, plateValue: '' })
const emit = defineEmits<{ selected: [file: File]; recognized: [plate: string] }>()
const camera = ref<HTMLInputElement>()
const gallery = ref<HTMLInputElement>()
const choosing = ref(false)
const error = ref('')
const ocrBusy = ref(false)
const ocrStatus = ref('')
const ocrCandidate = ref('')
const ocrConfidence = ref(0)
const ocrError = ref('')
const mobile = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent)
  || (/Macintosh/i.test(navigator.userAgent) && navigator.maxTouchPoints > 1)

function choose(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  error.value = ''
  if (!['image/jpeg', 'image/png'].includes(file.type) && (file.type || !/\.(jpe?g|png)$/i.test(file.name))) {
    error.value = 'Выберите фото в формате JPEG или PNG.'
  } else if (!file.size || file.size > 8 * 1024 * 1024) {
    error.value = 'Фото должно быть непустым файлом размером до 8 МиБ.'
  } else {
    // Some mobile pickers return an empty MIME type for known image extensions.
    const type = /\.png$/i.test(file.name) ? 'image/png' : 'image/jpeg'
    emit('selected', file.type ? file : new File([file], file.name, { type }))
    choosing.value = false
    ocrCandidate.value = ''
    ocrError.value = ''
  }
}

async function recognizePlate() {
  if (!props.file || ocrBusy.value) return
  ocrBusy.value = true
  ocrError.value = ''
  ocrCandidate.value = ''
  ocrStatus.value = 'Подготавливаем распознавание…'
  try {
    const result = await recognizeRussianPlate(props.file, status => { ocrStatus.value = status })
    ocrConfidence.value = result.confidence
    if (!result.candidate) {
      const recognizedText = result.text.trim().replace(/\s+/g, ' ').slice(0, 60)
      ocrError.value = recognizedText
        ? `OCR прочитал: «${recognizedText}». Сверьте с фото, введите номер вручную или переснимите крупнее.`
        : 'Не удалось уверенно прочитать номер. Проверьте его вручную или переснимите крупнее.'
      return
    }
    ocrCandidate.value = result.candidate
  } catch {
    ocrError.value = 'Распознавание недоступно. Проверьте интернет и номер вручную.'
  } finally {
    ocrBusy.value = false
    ocrStatus.value = ''
  }
}

const matchesManual = () => normalizeRussianPlate(props.plateValue) === normalizeRussianPlate(ocrCandidate.value)
</script>

<template>
  <div v-if="mobile">
    <button type="button" class="secondary" :aria-expanded="choosing" :aria-controls="inputId + '-sources'" @click="choosing = !choosing">
      {{ file ? 'Заменить фото' : 'Добавить фото' }}
    </button>
    <div v-show="choosing" :id="inputId + '-sources'" class="action-row photo-sources">
      <button type="button" class="secondary" :aria-label="cameraLabel" @click="camera?.click()">Сделать фото</button>
      <button type="button" class="secondary" @click="gallery?.click()">Выбрать из галереи</button>
    </div>
    <input ref="camera" hidden type="file" accept="image/jpeg,image/png" capture="environment" @change="choose" />
    <input :id="inputId" ref="gallery" hidden type="file" accept="image/jpeg,image/png" @change="choose" />
  </div>
  <label v-else :for="inputId">{{ label }}
    <input :id="inputId" type="file" accept="image/jpeg,image/png" @change="choose" />
  </label>
  <p v-if="props.file" class="small photo-filename" role="status">Выбрано: {{ props.file.name }}</p>
  <p v-if="error" class="small error-text" role="alert">{{ error }}</p>
  <div v-if="plateRecognition && props.file" class="plate-ocr">
    <p class="small muted">Распознавание работает на устройстве; фото в OCR-сервис не отправляется. При первом запуске загрузится русская модель (~2,6 МиБ).</p>
    <button type="button" class="secondary" :disabled="ocrBusy" @click="recognizePlate">
      {{ ocrBusy ? ocrStatus : 'Проверить номер на фото' }}
    </button>
    <div v-if="ocrCandidate" class="small" role="status">
      <p>Распознано: <strong>{{ ocrCandidate }}</strong> · уверенность OCR {{ ocrConfidence }}%.</p>
      <p v-if="ocrConfidence < 60" class="error-text">Низкая уверенность — внимательно сверьте символы.</p>
      <p v-else-if="matchesManual()">Совпадает с номером в заявке.</p>
      <p v-else>Не совпадает с номером в заявке. Сверьте фото и исправьте значение вручную.</p>
      <button type="button" class="text-button" @click="emit('recognized', ocrCandidate)">Использовать распознанный вариант</button>
    </div>
    <p v-if="ocrError" class="small error-text" role="status">{{ ocrError }}</p>
  </div>
</template>
