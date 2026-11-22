<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { requestPreview } from '../../api'

const props = defineProps<{ src: string; alt: string }>()
const emit = defineEmits<{ failure: [reason: unknown] }>()
const url = ref('')
const loading = ref(false)
const error = ref('')
let generation = 0
let controller: AbortController | undefined

function release() {
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
}

async function load() {
  const current = ++generation
  controller?.abort()
  controller = new AbortController()
  release()
  error.value = ''
  loading.value = true
  try {
    const blob = await requestPreview(props.src, controller.signal)
    if (current === generation) url.value = URL.createObjectURL(blob)
  } catch (reason) {
    if (current !== generation || controller.signal.aborted) return
    error.value = reason instanceof Error ? reason.message : 'Не удалось загрузить фото.'
    emit('failure', reason)
  } finally {
    if (current === generation) loading.value = false
  }
}

watch(() => props.src, () => { void load() }, { immediate: true })
onUnmounted(() => { generation++; controller?.abort(); release() })
</script>

<template>
  <p v-if="loading" role="status" class="small muted">Загружаем приватное фото…</p>
  <div v-else-if="error" class="preview-error">
    <p role="alert" class="small">{{ error }}</p>
    <button type="button" class="secondary" @click="load">Повторить загрузку фото</button>
  </div>
  <img v-else-if="url" class="evidence-preview" :src="url" :alt="alt" />
</template>
