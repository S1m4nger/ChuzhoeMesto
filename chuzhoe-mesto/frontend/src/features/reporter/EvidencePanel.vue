<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ApiError, request, uploadPhoto, type CaseDraft, type Evidence, type PhotoCategory } from '../../api'
import EvidencePreview from './EvidencePreview.vue'
import PhotoPicker from './PhotoPicker.vue'

const props = defineProps<{ item: CaseDraft; disabled: boolean; pending?: Partial<Record<PhotoCategory, File>> }>()
const emit = defineEmits<{ updated: [item: CaseDraft]; failure: [reason: unknown]; busy: [value: boolean] }>()
type Category = PhotoCategory
const categories = [
  { type: 'wide' as Category, title: 'Общий план', inputLabel: 'Фото общего плана', cameraLabel: 'Сделать фото общего плана', help: 'Автомобиль и знак или разметка парковочного места в одном кадре.' },
  { type: 'plate' as Category, title: 'Госномер крупным планом', inputLabel: 'Фото госномера', cameraLabel: 'Сделать фото госномера', help: 'Крупный план госномера. Проверьте, что введённый вручную номер совпадает с фотографией.' },
]
const files = reactive<Record<Category, File | null>>({ wide: props.pending?.wide ?? null, plate: props.pending?.plate ?? null })
const errors = reactive<Record<Category, string>>({ wide: '', plate: '' })
const active = ref<Category | null>(null)
const removing = ref<string | null>(null)
const conflict = ref(false)
const count = computed(() => props.item.evidence?.length ?? 0)
const evidenceFor = (type: Category) => props.item.evidence?.find(item => item.evidence_type === type)

function report(reason: unknown, type: Category) {
  if (reason instanceof ApiError && reason.status === 409) conflict.value = true
  errors[type] = reason instanceof Error ? reason.message : 'Не удалось сохранить изменения.'
  emit('failure', reason)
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
    files.wide = null
    files.plate = null
    errors.wide = ''
    errors.plate = ''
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
    <h2 id="evidence-heading" tabindex="-1">Фотографии <span class="muted">{{ count }} из 2</span></h2>
    <p class="muted small">Добавьте два кадра и проверьте каждый самостоятельно. Фотографии не являются автоматическим подтверждением нарушения. Оригиналы хранятся приватно; здесь показаны уменьшенные копии без EXIF.</p>
    <div v-if="conflict" class="message info" role="status">
      <p>Черновик изменился или фото этой категории уже загружено. Обновите карточку перед следующей попыткой. Выбранные файлы будут сброшены.</p>
      <button type="button" class="secondary" :disabled="disabled" @click="reload">Обновить фотографии</button>
    </div>
    <div class="evidence-grid">
      <article v-for="category in categories" :key="category.type" class="panel evidence-card">
        <h3>{{ category.title }}</h3>
        <p class="small muted">{{ category.help }}</p>
        <template v-if="evidenceFor(category.type)">
          <EvidencePreview :key="evidenceFor(category.type)!.id" :src="evidenceFor(category.type)!.preview_url" :alt="category.title + ', загружено вами'" @failure="emit('failure', $event)" />
          <p class="small muted">Доступно до {{ new Date(evidenceFor(category.type)!.expires_at).toLocaleDateString('ru-RU') }}</p>
          <template v-if="item.status === 'draft'">
            <div v-if="removing === evidenceFor(category.type)!.id" class="remove-confirm">
              <p class="small">Удалить фотографию из черновика? После удаления можно загрузить новый кадр.</p>
              <div class="action-row">
                <button type="button" class="secondary danger" :disabled="disabled" @click="remove(evidenceFor(category.type)!)">Подтвердить удаление</button>
                <button type="button" class="text-button" :disabled="disabled" @click="removing = null">Отмена</button>
              </div>
            </div>
            <button v-else type="button" class="text-button danger" :disabled="disabled" @click="removing = evidenceFor(category.type)!.id">Удалить {{ category.type === 'wide' ? 'общий план' : 'фото госномера' }}</button>
          </template>
        </template>
        <form v-else-if="item.status === 'draft'" @submit.prevent="upload(category.type)">
          <p class="small muted">Фотография ещё не добавлена.</p>
          <fieldset :disabled="disabled || conflict">
            <PhotoPicker :input-id="`photo-${category.type}`" :label="category.inputLabel" :camera-label="category.cameraLabel" :file="files[category.type]" @selected="files[category.type] = $event" />
            <button type="submit" class="secondary" :disabled="!files[category.type]">{{ active === category.type ? 'Загружаем…' : 'Загрузить ' + (category.type === 'wide' ? 'общий план' : 'фото госномера') }}</button>
          </fieldset>
        </form>
        <p v-else class="small muted">Фотография не добавлена.</p>
        <p v-if="errors[category.type]" class="small error-text" role="alert">{{ errors[category.type] }}</p>
      </article>
    </div>
    <p class="small muted">JPEG или PNG, до 8 МиБ и 24 мегапикселей, не более 8192 пикселей по каждой стороне. Одна фотография каждой категории.</p>
  </section>
</template>
