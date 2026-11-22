<script setup lang="ts">
import { onUnmounted, ref } from 'vue'

export interface DraftForm {
  plate_raw: string
  address_raw: string
  narrative: string
  captured_at: string
  latitude: number | null
  longitude: number | null
}

const props = defineProps<{ form: DraftForm; prefix: string }>()
const locating = ref(false)
const locationMessage = ref('')
const suggestedAddress = ref('')
let attempt = 0

function locate() {
  locationMessage.value = ''
  suggestedAddress.value = ''
  if (!window.isSecureContext || !navigator.geolocation) {
    locationMessage.value = 'Геолокация недоступна. Укажите адрес вручную — этого достаточно для черновика.'
    return
  }
  locating.value = true
  const current = ++attempt
  navigator.geolocation.getCurrentPosition(async position => {
    if (current !== attempt) return
    const latitude = Number(position.coords.latitude.toFixed(6))
    const longitude = Number(position.coords.longitude.toFixed(6))
    props.form.latitude = latitude
    props.form.longitude = longitude
    locationMessage.value = 'Координаты получены. Ищем примерный адрес…'
    const controller = new AbortController()
    const timeout = window.setTimeout(() => controller.abort(), 8000)
    try {
      const url = new URL('https://nominatim.openstreetmap.org/reverse')
      url.search = new URLSearchParams({ format: 'jsonv2', lat: String(latitude), lon: String(longitude), zoom: '18', addressdetails: '1' }).toString()
      const response = await fetch(url, { headers: { Accept: 'application/json' }, signal: controller.signal })
      if (!response.ok) throw new Error('Geocoder unavailable')
      const result = await response.json()
      if (current !== attempt) return
      const address = typeof result.display_name === 'string' ? result.display_name.trim() : ''
      if (!address) throw new Error('Address missing')
      suggestedAddress.value = address
      locationMessage.value = props.form.address_raw.trim()
        ? 'Адрес найден. Проверьте его и при необходимости замените вручную.'
        : 'Найден приблизительный адрес. Проверьте его перед сохранением.'
    } catch {
      if (current !== attempt) return
      locationMessage.value = 'Координаты сохранены, адрес найти не удалось. Введите его вручную.'
    } finally {
      window.clearTimeout(timeout)
      if (current === attempt) locating.value = false
    }
  }, () => {
    if (current !== attempt) return
    locating.value = false
    locationMessage.value = 'Не удалось получить местоположение. Укажите адрес вручную; доступ к геолокации не обязателен.'
  }, { enableHighAccuracy: false, maximumAge: 0, timeout: 10000 })
}

function removeLocation() {
  attempt++
  locating.value = false
  props.form.latitude = null
  props.form.longitude = null
  suggestedAddress.value = ''
  locationMessage.value = 'Координаты удалены из формы. Сохраните изменения.'
}

function useSuggestedAddress() {
  props.form.address_raw = suggestedAddress.value
  suggestedAddress.value = ''
  locationMessage.value = 'Адрес добавлен в поле. Проверьте и при необходимости исправьте его.'
}

onUnmounted(() => { attempt++ })
</script>

<template>
  <label :for="`${prefix}-plate`">Госномер, указанный вами
    <input :id="`${prefix}-plate`" v-model="form.plate_raw" name="plate_raw" required maxlength="20" autocomplete="off" spellcheck="false" />
  </label>
  <label :for="`${prefix}-address`">Адрес наблюдения
    <textarea :id="`${prefix}-address`" v-model="form.address_raw" name="address_raw" required maxlength="500" rows="2"></textarea>
  </label>
  <div class="location-tools">
    <p :id="`${prefix}-location-help`" class="small muted">По вашему запросу координаты будут переданы OpenStreetMap Nominatim для поиска приблизительного адреса. Сервис также получит IP-адрес устройства. Адрес можно исправить вручную; если не хотите передавать координаты, введите адрес сами. Данные карты © <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a>.</p>
    <div class="action-row">
      <button type="button" class="secondary" :disabled="locating" :aria-describedby="`${prefix}-location-help`" @click="locate">{{ locating ? 'Определяем адрес…' : 'Определить адрес по местоположению' }}</button>
      <button v-if="form.latitude !== null || locating" type="button" class="text-button" @click="removeLocation">Убрать координаты</button>
    </div>
    <p v-if="form.latitude !== null && form.longitude !== null" class="small">Координаты: {{ form.latitude }}, {{ form.longitude }}</p>
    <div v-if="suggestedAddress" class="message info" role="group" aria-label="Предложенный адрес">
      <p>{{ suggestedAddress }}</p>
      <button type="button" class="secondary" @click="useSuggestedAddress">Подставить найденный адрес</button>
    </div>
    <p v-if="locationMessage" role="status" class="small muted">{{ locationMessage }}</p>
  </div>
  <label :for="`${prefix}-captured-at`">Дата и время наблюдения
    <input :id="`${prefix}-captured-at`" v-model="form.captured_at" name="captured_at" type="datetime-local" required :aria-describedby="`${prefix}-time-help`" />
  </label>
  <p :id="`${prefix}-time-help`" class="field-help">Время в часовом поясе вашего устройства.</p>
  <label :for="`${prefix}-narrative`">Что вы наблюдали <span class="optional">(необязательно)</span>
    <textarea :id="`${prefix}-narrative`" v-model="form.narrative" name="narrative" maxlength="4000" rows="5" :aria-describedby="`${prefix}-narrative-help`"></textarea>
  </label>
  <p :id="`${prefix}-narrative-help`" class="field-help">Укажите только проверенные вами сведения. Не добавляйте лишние персональные данные.</p>
  <aside class="message info" role="note">
    <strong>Указывайте только достоверные сведения.</strong>
    Заведомо ложный донос о совершении преступления может повлечь ответственность по статье 306 УК РФ.
    Приложение не устанавливает факт нарушения — описывайте только то, что наблюдали лично.
    <a href="https://epp.genproc.gov.ru/ru/proc_27/activity/legal-education/explain/e8317695/" target="_blank" rel="noopener noreferrer">Разъяснение прокуратуры</a>.
  </aside>
</template>
