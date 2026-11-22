<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{ label: string; cameraLabel: string; inputId: string; file: File | null }>()
const emit = defineEmits<{ selected: [file: File] }>()
const camera = ref<HTMLInputElement>()
const gallery = ref<HTMLInputElement>()
const choosing = ref(false)
const error = ref('')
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
  }
}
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
</template>
