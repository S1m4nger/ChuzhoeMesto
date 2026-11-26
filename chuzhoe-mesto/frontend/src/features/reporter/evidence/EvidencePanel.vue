<script setup lang="ts">
import { computed, nextTick, reactive, ref } from 'vue'
import { ApiError, request } from '../../../shared/api'
import CameraCapture from '../camera/CameraCapture.vue'
import type { CaseDraft, Evidence, PhotoCategory } from '../types'
import { uploadPhoto } from './api'
import EvidencePreview from './EvidencePreview.vue'
import PhotoPicker from './PhotoPicker.vue'
import { isMobileDevice, photosForReport } from './photoCategories'

const props = defineProps<{ item: CaseDraft; disabled: boolean; pending?: Partial<Record<PhotoCategory, File>> }>()
const emit = defineEmits<{ updated: [item: CaseDraft]; failure: [reason: unknown]; busy: [value: boolean] }>()
type Category = PhotoCategory
const files = reactive<Record<Category, File | null>>({
  plate: props.pending?.plate ?? null,
  vehicle_rear: props.pending?.vehicle_rear ?? null,
  wide: props.pending?.wide ?? null,
})
const errors = reactive<Record<Category, string>>({ plate: '', vehicle_rear: '', wide: '' })
const active = ref<Category | null>(null)
const removing = ref<string | null>(null)
const cameraCategory = ref<Category | null>(null)
const conflict = ref(false)
const expectedPhotos = computed(() => photosForReport(props.item.report_type))
const evidenceFor = (type: Category) => props.item.evidence?.find(item => item.evidence_type === type)
const count = computed(() => expectedPhotos.value.filter(({ type }) => evidenceFor(type)).length)
const categories = computed(() => props.item.status === 'draft'
  ? expectedPhotos.value
  : expectedPhotos.value.filter(({ type }) => evidenceFor(type)))

function report(reason: unknown, type: Category) {
  if (reason instanceof ApiError && reason.status === 409) conflict.value = true
  errors[type] = reason instanceof Error ? reason.message : 'Не удалось сохранить изменения.'
  emit('failure', reason)
}

async function closeCamera(captured?: Partial<Record<Category, File>>) {
  const type = cameraCategory.value
  cameraCategory.value = null
  if (!type) return
  const file = captured?.[type]
  if (file) {
    files[type] = file
    await upload(type)
  }
  await nextTick()
  const focusId = file ? `evidence-${type}-heading` : `capture-${type}`
  document.getElementById(focusId)?.focus()
}

async function upload(type: Category) {
  const file = files[type]
  if (!file || props.disabled || active.value) return
  errors[type] = ''
  active.value = type
  emit('busy', true)
  try {
    const item = await uploadPhoto(props.item, type, file)
    files[type] = null
    conflict.value = false
    emit('updated', item)
  } catch (reason) {
    report(reason, type)
  } finally {
    active.value = null
    emit('busy', false)
  }
}

async function remove(evidence: Evidence) {
  if (props.disabled || active.value) return
  active.value = evidence.evidence_type
  emit('busy', true)
  errors[evidence.evidence_type] = ''
  try {
    const result = await request<{ case: CaseDraft }>(`/cases/${props.item.id}/evidence/${evidence.id}`, { revision: props.item.revision }, 'DELETE')
    removing.value = null
    conflict.value = false
    emit('updated', result.case)
  } catch (reason) {
    report(reason, evidence.evidence_type)
  } finally {
    active.value = null
    emit('busy', false)
  }
}

async function reload() {
  emit('busy', true)
  try {
    const result = await request<{ case: CaseDraft }>(`/cases/${props.item.id}`)
    conflict.value = false
    removing.value = null
    for (const { type } of expectedPhotos.value) {
      files[type] = null
      errors[type] = ''
    }
    emit('updated', result.case)
  } catch (reason) {
    emit('failure', reason)
  } finally {
    emit('busy', false)
  }
}
</script>

<template>
  <section class="evidence-section" aria-labelledby="evidence-heading">
    <CameraCapture v-if="cameraCategory" :category="cameraCategory" :report-type="item.report_type" @capture="closeCamera" @cancel="closeCamera()" />
    <h2 id="evidence-heading" tabindex="-1">Фотографии <span v-if="item.status === 'draft'" class="muted">{{ count }} из {{ expectedPhotos.length }}</span></h2>
    <p v-if="item.status === 'draft'" class="muted small">Добавьте фотографии и проверьте каждый кадр.</p>
    <p v-if="count" class="muted small">Оригиналы хранятся приватно. Здесь показаны уменьшенные копии без EXIF.</p>
    <p v-else-if="item.status !== 'draft'" class="muted small">Фотографии недоступны.</p>
    <div v-if="conflict" class="message info" role="status">
      <p>Черновик изменился или фото этой категории уже загружено. Обновите карточку перед следующей попыткой. Выбранные файлы будут сброшены.</p>
      <button type="button" class="secondary" :disabled="disabled" @click="reload">Обновить фотографии</button>
    </div>
    <div class="evidence-grid">
      <article v-for="category in categories" :key="category.type" class="panel evidence-card">
        <h3 :id="`evidence-${category.type}-heading`" tabindex="-1">{{ category.title }}</h3>
        <p class="small muted">{{ category.help }}</p>
        <template v-if="evidenceFor(category.type)">
          <EvidencePreview :key="evidenceFor(category.type)!.id" :src="evidenceFor(category.type)!.preview_url" :alt="category.title + ', загружено вами'" @failure="emit('failure', $event)" />
          <p class="small muted">Доступно до {{ new Date(evidenceFor(category.type)!.expires_at).toLocaleDateString('ru-RU') }}</p>
          <template v-if="item.status === 'draft'">
            <div v-if="removing === evidenceFor(category.type)!.id" class="remove-confirm">
              <p class="small">Удалить фотографию из черновика? После удаления можно добавить новый кадр.</p>
              <div class="action-row">
                <button type="button" class="secondary danger" :disabled="disabled" @click="remove(evidenceFor(category.type)!)">Подтвердить удаление</button>
                <button type="button" class="text-button" :disabled="disabled" @click="removing = null">Отмена</button>
              </div>
            </div>
            <button v-else type="button" class="text-button danger" :disabled="disabled" @click="removing = evidenceFor(category.type)!.id">Удалить {{ category.action }}</button>
          </template>
        </template>
        <form v-else-if="item.status === 'draft'" @submit.prevent="upload(category.type)">
          <p class="small muted">Фотография ещё не добавлена.</p>
          <fieldset :disabled="disabled || conflict">
            <button v-if="isMobileDevice" :id="`capture-${category.type}`" type="button" class="secondary" @click="cameraCategory = category.type">
              {{ files[category.type] ? 'Переснять ' + category.action : 'Снять ' + category.action }}
            </button>
            <PhotoPicker v-else :input-id="`photo-${category.type}`" :label="category.label" :file="files[category.type]" @selected="files[category.type] = $event" />
            <button v-if="!isMobileDevice || files[category.type]" type="submit" class="secondary" :disabled="!files[category.type]">
              {{ active === category.type ? 'Загружаем…' : 'Загрузить ' + category.action }}
            </button>
          </fieldset>
        </form>
        <p v-if="errors[category.type]" class="small error-text" role="alert">{{ errors[category.type] }}</p>
      </article>
    </div>
    <p v-if="item.status === 'draft' && !isMobileDevice" class="small muted">JPEG или PNG, до 8 МиБ и 24 мегапикселей, не более 8192 пикселей по каждой стороне. Одна фотография каждой категории.</p>
  </section>
</template>
