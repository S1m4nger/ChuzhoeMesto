<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { findRussianPlate } from './plateFormat'
import { recognizeRussianPlate, type PlateRegion } from './plateOcr'

const props = defineProps<{ file: File; plateValue: string; region?: PlateRegion }>()
const emit = defineEmits<{ recognized: [plate: string] }>()
const busy = ref(false)
const status = ref('')
const candidate = ref('')
const confidence = ref(0)
const error = ref('')
const editing = ref(false)
const commercial = ref(false)
const prefix = ref('')
const digits = ref('')
const suffix = ref('')
const regionCode = ref('')
const manualError = ref('')
const previewUrl = URL.createObjectURL(props.file)

onUnmounted(() => URL.revokeObjectURL(previewUrl))

async function recognizePlate() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  candidate.value = ''
  editing.value = false
  status.value = 'Подготавливаем распознавание…'
  try {
    const result = await recognizeRussianPlate(props.file, progress => { status.value = progress }, props.region)
    confidence.value = result.confidence
    if (!result.candidate) {
      error.value = 'Не удалось прочитать российский автомобильный номер. Введите видимые символы вручную или добавьте более чёткое фото.'
      return
    }
    candidate.value = result.candidate
  } catch {
    error.value = 'Распознавание недоступно. Попробуйте снова или введите номер вручную.'
  } finally {
    busy.value = false
    status.value = ''
  }
}

function editPlate() {
  commercial.value = /^\D{2}/.test(candidate.value)
  const prefixLength = commercial.value ? 2 : 1
  const seriesLength = commercial.value ? 5 : 6
  prefix.value = candidate.value.slice(0, prefixLength)
  digits.value = candidate.value.slice(prefixLength, prefixLength + 3)
  suffix.value = candidate.value.slice(prefixLength + 3, seriesLength)
  regionCode.value = candidate.value.slice(seriesLength)
  manualError.value = ''
  editing.value = true
}

function changeLayout() {
  prefix.value = ''
  suffix.value = ''
  manualError.value = ''
}

function confirmManualPlate() {
  const regionPattern = commercial.value ? /^\d{2}$/ : /^\d{2,3}$/
  if (prefix.value.length !== (commercial.value ? 2 : 1) || !/^\d{3}$/.test(digits.value)
    || (!commercial.value && suffix.value.length !== 2) || !regionPattern.test(regionCode.value)) {
    manualError.value = 'Заполните все поля номера и укажите код региона.'
    return
  }
  const plate = findRussianPlate(`${prefix.value}${digits.value}${commercial.value ? '' : suffix.value}${regionCode.value}`)
  if (!plate) {
    manualError.value = 'Проверьте формат номера и укажите код региона.'
    return
  }
  emit('recognized', plate)
}
</script>

<template>
  <div class="plate-ocr">
    <img class="plate-preview" :src="previewUrl" alt="Фото госномера для сверки" />
    <p v-if="plateValue" class="small" role="status">Подтверждённый госномер: <strong>{{ plateValue }}</strong>.</p>
    <template v-else>
      <button type="button" class="secondary" :disabled="busy" @click="recognizePlate">
        {{ busy ? status : 'Распознать номер на фото' }}
      </button>
      <div v-if="candidate" class="small" role="status">
        <p>Распознано: <strong>{{ candidate }}</strong> · уверенность OCR {{ confidence }}%. Сверьте каждый символ с фото.</p>
        <p v-if="confidence < 60" class="error-text">Низкая уверенность. Исправьте номер или добавьте более чёткое фото.</p>
        <button type="button" class="text-button" @click="emit('recognized', candidate)">Использовать распознанный вариант</button>
      </div>
      <p v-if="error" class="small error-text" role="status">{{ error }}</p>
      <fieldset v-if="!busy && (editing || error)" class="manual-plate">
        <legend>Госномер вручную</legend>
        <div class="plate-fields" :class="{ 'plate-fields-commercial': commercial }" @keydown.enter.prevent="confirmManualPlate">
          <label>{{ commercial ? 'Две буквы' : 'Буква' }}
            <input v-model.trim="prefix" type="text" :maxlength="commercial ? 2 : 1" :placeholder="commercial ? 'АВ' : 'А'" autocomplete="off" spellcheck="false" />
          </label>
          <label>Три цифры
            <input v-model.trim="digits" type="text" inputmode="numeric" maxlength="3" placeholder="123" autocomplete="off" />
          </label>
          <label v-if="!commercial">Две буквы
            <input v-model.trim="suffix" type="text" maxlength="2" placeholder="ВС" autocomplete="off" spellcheck="false" />
          </label>
          <label>Регион
            <input v-model.trim="regionCode" type="text" inputmode="numeric" :maxlength="commercial ? 2 : 3" placeholder="96" autocomplete="off" />
          </label>
        </div>
        <label class="plate-layout">
          <input v-model="commercial" type="checkbox" @change="changeLayout" />
          Две буквы в начале номера
        </label>
        <p v-if="manualError" class="small error-text" role="alert">{{ manualError }}</p>
        <button type="button" class="secondary" @click="confirmManualPlate">Подтвердить госномер</button>
      </fieldset>
      <button v-else-if="candidate && !busy" type="button" class="text-button" @click="editPlate">Исправить госномер</button>
    </template>
  </div>
</template>

<style scoped>
.plate-preview { display: block; max-width: 100%; height: auto; }
.manual-plate { min-width: 0; margin: 12px 0 0; padding: 0; border: 0; }
.manual-plate legend { font-weight: 600; margin-bottom: 8px; }
.plate-fields { display: grid; grid-template-columns: 1fr 1.2fr 1.2fr 1fr; gap: 6px; }
.plate-fields-commercial { grid-template-columns: 1fr 1fr 1fr; }
.plate-fields label { display: flex; flex-direction: column; justify-content: space-between; margin-bottom: 10px; min-width: 0; }
.plate-fields input { padding-inline: 4px; text-align: center; text-transform: uppercase; }
.plate-layout { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.plate-layout input { width: auto; margin: 0; }
</style>
