<script setup lang="ts">
import { ref } from 'vue'

defineProps<{ label: string; inputId: string; file: File | null }>()
const emit = defineEmits<{ selected: [file: File] }>()
const error = ref('')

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
    const type = /\.png$/i.test(file.name) ? 'image/png' : 'image/jpeg'
    emit('selected', file.type ? file : new File([file], file.name, { type }))
  }
}
</script>

<template>
  <label :for="inputId">{{ label }}
    <input :id="inputId" type="file" accept="image/jpeg,image/png" @change="choose" />
  </label>
  <p v-if="file" class="small photo-filename" role="status">Выбрано: {{ file.name }}</p>
  <p v-if="error" class="small error-text" role="alert">{{ error }}</p>
</template>
