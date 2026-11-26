<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ApiError, request } from '../../shared/api'
import AuthForm from '../auth/AuthForm.vue'
import type { Credentials, User } from '../auth/types'
import CameraCapture from './camera/CameraCapture.vue'
import CaseList from './draft/CaseList.vue'
import DraftFields, { type DraftForm } from './draft/DraftFields.vue'
import { caseStatus, formatTime, reportLabel, reportTypeLabels } from './draft/presentation'
import EvidencePanel from './evidence/EvidencePanel.vue'
import PhotoPicker from './evidence/PhotoPicker.vue'
import { uploadPhoto } from './evidence/api'
import { isMobileDevice, photosForReport } from './evidence/photoCategories'
import PlateRecognition from './plate/PlateRecognition.vue'
import type { PlateRegion } from './plate/plateOcr'
import SubmissionPanel from './submission/SubmissionPanel.vue'
import type { CaseDraft, PhotoCategory, ReportType } from './types'

const path = ref(window.location.pathname)
const user = ref<User | null>(null)
const booting = ref(true)
const busy = ref(false)
const loading = ref(false)
const error = ref('')
const notice = ref('')
const drafts = ref<CaseDraft[]>([])
const selected = ref<CaseDraft | null>(null)
const nextOffset = ref<number | null>(null)
const credentials = reactive<Credentials>({ email: '', password: '', display_name: '' })
const localNow = () => {
  const now = new Date()
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}
const emptyForm = (): DraftForm => ({ plate_raw: '', address_raw: '', captured_at: localNow(), narrative: '', latitude: null, longitude: null })
const draft = reactive<DraftForm>(emptyForm())
const reportType = ref<ReportType>()
const emptyPhotos = (): Record<PhotoCategory, File | null> => ({ plate: null, vehicle_rear: null, wide: null })
const photos = reactive(emptyPhotos())
const photoCategories = computed(() => photosForReport(reportType.value))
const reportChoices = [
  { value: 'parking', help: 'Госномер и общий план места.' },
  { value: 'accessible_parking', help: 'Госномер, задняя часть автомобиля и общий план парковочного места.' },
] as const
const cameraOpen = ref(false)
const cameraCategory = ref<PhotoCategory>()
const platePhotoRevision = ref(0)
const plateRegion = ref<PlateRegion>()
const pendingPhotos = ref<{ id: string; files: Partial<Record<PhotoCategory, File>> }>()
const savingPhoto = ref('')
const edit = reactive<DraftForm>(emptyForm())
const editing = ref(false)
const editRevision = ref(0)
const editConflict = ref(false)
const isRegister = computed(() => path.value === '/register')
const isNew = computed(() => path.value === '/new')
const isDetail = computed(() => /^\/cases\/[^/]+$/.test(path.value))
let navigation = 0

watch(isNew, () => {
  cameraCategory.value = undefined
  cameraOpen.value = false
})

function chooseReportType(type: ReportType) {
  if (reportType.value === type) return
  reportType.value = type
  photos.wide = null
  photos.vehicle_rear = null
  error.value = ''
}

function setPhoto(type: PhotoCategory, file: File, region?: PlateRegion) {
  photos[type] = file
  if (type === 'plate') {
    draft.plate_raw = ''
    plateRegion.value = region
    platePhotoRevision.value++
  }
}

function openCamera(category?: PhotoCategory) {
  if (!reportType.value) return
  cameraCategory.value = category
  cameraOpen.value = true
}

async function closeCamera(captured?: Partial<Record<PhotoCategory, File>>, region?: PlateRegion) {
  for (const { type } of photoCategories.value) {
    const file = captured?.[type]
    if (file) setPhoto(type, file, region)
  }
  cameraOpen.value = false
  await nextTick()
  document.getElementById(captured ? 'new-photos-heading' : 'open-camera')?.focus()
}

function clearPrivateState() {
  drafts.value = []
  selected.value = null
  nextOffset.value = null
  editing.value = false
  editConflict.value = false
  Object.assign(edit, emptyForm())
  Object.assign(draft, emptyForm())
  Object.assign(photos, emptyPhotos())
  reportType.value = undefined
  pendingPhotos.value = undefined
}

function showError(reason: unknown) {
  if (reason instanceof ApiError && reason.status === 401 && user.value) {
    user.value = null
    clearPrivateState()
    window.history.replaceState({}, '', '/login')
    path.value = '/login'
    notice.value = 'Сессия завершилась. Войдите снова, чтобы продолжить.'
    error.value = ''
    navigation++
    return
  }
  error.value = reason instanceof Error ? reason.message : 'Произошла ошибка. Попробуйте снова.'
}

async function loadPage(append = false) {
  const current = ++navigation
  error.value = ''
  selected.value = null
  editing.value = false
  editConflict.value = false
  if (!user.value || isNew.value) {
    loading.value = false
    return
  }
  loading.value = true
  try {
    if (isDetail.value) {
      const result = await request<{ case: CaseDraft }>(`/cases/${encodeURIComponent(path.value.split('/')[2]!)}`)
      if (current === navigation) selected.value = result.case
    } else {
      const offset = append ? nextOffset.value ?? 0 : 0
      const result = await request<{ items: CaseDraft[]; next_offset: number | null }>(`/cases?limit=20&offset=${offset}`)
      if (current === navigation) {
        drafts.value = append ? [...drafts.value, ...result.items] : result.items
        nextOffset.value = result.next_offset
      }
    }
  } catch (reason) {
    if (current === navigation) showError(reason)
  } finally {
    if (current === navigation || !user.value) loading.value = false
  }
}

function go(destination: string) {
  if (busy.value) return
  window.history.pushState({}, '', destination)
  path.value = destination
  error.value = ''
  notice.value = ''
  credentials.password = ''
  void loadPage()
}

async function authenticate() {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const body = isRegister.value ? { ...credentials } : { email: credentials.email, password: credentials.password }
    const result = await request<{ user: User }>(isRegister.value ? '/auth/register' : '/auth/login', body)
    user.value = result.user
    credentials.password = ''
    window.history.replaceState({}, '', '/cases')
    path.value = '/cases'
    await loadPage()
  } catch (reason) {
    showError(reason)
  } finally {
    credentials.password = ''
    busy.value = false
  }
}

async function logout() {
  busy.value = true
  error.value = ''
  try {
    await request<void>('/auth/logout', undefined, 'POST')
    navigation++
    user.value = null
    clearPrivateState()
    credentials.email = ''
    credentials.password = ''
    window.history.replaceState({}, '', '/login')
    path.value = '/login'
    notice.value = 'Вы вышли из аккаунта.'
  } catch (reason) {
    showError(reason)
  } finally {
    busy.value = false
  }
}

async function saveDraft() {
  const type = reportType.value
  if (busy.value || !type) return
  const address = draft.address_raw.trim()
  if (!address) {
    error.value = 'Укажите адрес наблюдения.'
    return
  }
  const capturedAt = new Date(draft.captured_at)
  if (!Number.isFinite(capturedAt.getTime())) {
    error.value = 'Укажите дату и время наблюдения.'
    return
  }
  const categories = photoCategories.value
  const files: Partial<Record<PhotoCategory, File>> = {}
  for (const category of categories) {
    const file = photos[category.type]
    if (!file) {
      error.value = type === 'parking'
        ? 'Добавьте фото госномера и общего плана.'
        : 'Добавьте фото госномера, задней части автомобиля и общего плана.'
      return
    }
    files[category.type] = file
  }
  if (!draft.plate_raw) {
    error.value = 'Распознайте госномер на фото, сверьте символы и подтвердите результат.'
    return
  }
  const current = navigation
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const result = await request<{ case: CaseDraft }>('/cases', {
      ...draft,
      report_type: type,
      address_raw: address,
      captured_at: capturedAt.toISOString(),
    })
    let item = result.case
    if (current !== navigation) return
    Object.assign(draft, emptyForm())
    Object.assign(photos, emptyPhotos())
    let uploadError: unknown
    try {
      for (const { type, action } of categories) {
        savingPhoto.value = `Загружаем ${action}…`
        item = await uploadPhoto(item, type, files[type]!)
        delete files[type]
      }
    } catch (reason) {
      uploadError = reason
    }
    if (current !== navigation) return
    reportType.value = undefined
    navigation++
    loading.value = false
    window.history.pushState({}, '', `/cases/${encodeURIComponent(item.id)}`)
    path.value = window.location.pathname
    selected.value = item
    if (uploadError) {
      pendingPhotos.value = { id: item.id, files }
      showError(uploadError)
      if (user.value) notice.value = 'Черновик сохранён. Повторите загрузку недостающих фото в карточке.'
    } else {
      pendingPhotos.value = undefined
      notice.value = 'Черновик сохранён в вашем личном кабинете.'
    }
  } catch (reason) {
    if (current === navigation) showError(reason)
  } finally {
    savingPhoto.value = ''
    busy.value = false
  }
}

function applyCase(item: CaseDraft) {
  if (user.value && path.value === `/cases/${item.id}`) selected.value = item
  if (pendingPhotos.value?.id === item.id) {
    for (const photo of item.evidence ?? []) delete pendingPhotos.value.files[photo.evidence_type]
    if (!Object.keys(pendingPhotos.value.files).length) pendingPhotos.value = undefined
  }
}

function applySubmission(item: CaseDraft, message: string) {
  if (!user.value || path.value !== `/cases/${item.id}`) return
  applyCase(item)
  notice.value = message
}

function hasRequiredPhotos(item: CaseDraft) {
  return photosForReport(item.report_type).every(({ type }) => item.evidence?.some(photo => photo.evidence_type === type))
}

function localInput(value: string) {
  const captured = new Date(value)
  return new Date(captured.getTime() - captured.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}

function startEditing() {
  if (!selected.value || busy.value) return
  const item = selected.value
  Object.assign(edit, {
    plate_raw: item.plate_raw, address_raw: item.address_raw, narrative: item.narrative,
    captured_at: localInput(item.captured_at),
    latitude: item.latitude ?? null, longitude: item.longitude ?? null,
  })
  editRevision.value = item.revision
  editConflict.value = false
  editing.value = true
  error.value = ''
  notice.value = ''
}

async function saveEdits() {
  if (!selected.value || busy.value) return
  const id = selected.value.id
  const current = navigation
  busy.value = true
  error.value = ''
  try {
    const result = await request<{ case: CaseDraft }>(`/cases/${id}`, {
      ...edit,
      captured_at: edit.captured_at === localInput(selected.value.captured_at) ? selected.value.captured_at : new Date(edit.captured_at).toISOString(),
      revision: editRevision.value,
    }, 'PATCH')
    if (current === navigation) {
      applyCase(result.case)
      editing.value = false
      editConflict.value = false
      notice.value = 'Изменения черновика сохранены.'
    }
  } catch (reason) {
    if (current === navigation) {
      if (reason instanceof ApiError && reason.status === 409) editConflict.value = true
      showError(reason)
    }
  } finally {
    busy.value = false
  }
}

function previewFailure(reason: unknown) {
  if (reason instanceof ApiError && reason.status === 401) showError(reason)
}

function focusPhotos() {
  document.getElementById('evidence-heading')?.focus()
}

function focusSubmission() {
  document.getElementById('submission-heading')?.focus()
}

function onPopState() {
  path.value = window.location.pathname
  notice.value = ''
  void loadPage()
}

onMounted(async () => {
  window.addEventListener('popstate', onPopState)
  try {
    const result = await request<{ user: User }>('/me')
    user.value = result.user
    if (!['/new', '/cases'].includes(path.value) && !isDetail.value) {
      window.history.replaceState({}, '', '/cases')
      path.value = '/cases'
    }
    await loadPage()
  } catch (reason) {
    if (!(reason instanceof ApiError && reason.status === 401)) showError(reason)
    if (path.value !== '/register') {
      window.history.replaceState({}, '', '/login')
      path.value = '/login'
    }
  } finally {
    booting.value = false
  }
})

onUnmounted(() => window.removeEventListener('popstate', onPopState))
</script>

<template>
  <a class="skip-link" href="#main">Перейти к содержимому</a>
  <header class="site-header">
    <a class="brand" href="/" @click.prevent="go(user ? '/cases' : '/login')"><span class="brand-symbol" aria-hidden="true">М</span>ЧужоеМесто</a>
    <nav v-if="user" aria-label="Личный кабинет">
      <a href="/cases" :aria-current="path === '/cases' ? 'page' : undefined" @click.prevent="go('/cases')">Мои черновики</a>
      <button type="button" class="text-button" :disabled="busy" @click="logout">Выйти</button>
    </nav>
    <span v-else class="header-note">Личный кабинет заявителя</span>
  </header>

  <main id="main" tabindex="-1">
    <p v-if="booting" role="status" class="panel">Проверяем сессию…</p>
    <template v-else>
      <div v-if="error && (!isNew || cameraOpen)" class="message error" role="alert">{{ error }}</div>
      <div v-if="notice" class="message success" role="status">{{ notice }}</div>

      <AuthForm v-if="!user" :credentials="credentials" :is-register="isRegister" :busy="busy" @authenticate="authenticate" @navigate="go" />

      <template v-else>
        <section v-if="isNew" class="content-narrow" aria-labelledby="new-heading">
          <a href="/cases" class="back-link" @click.prevent="go('/cases')">← Мои черновики</a>
          <h1 id="new-heading">Новый черновик</h1>
          <fieldset class="panel report-types" :disabled="busy || cameraOpen">
            <legend>Вид обращения</legend>
            <label v-for="choice in reportChoices" :key="choice.value" class="report-option">
              <input type="radio" name="report_type" :value="choice.value" :checked="reportType === choice.value"
                :aria-label="reportTypeLabels[choice.value]" :aria-describedby="`report-help-${choice.value}`"
                @change="chooseReportType(choice.value)" />
              <span>{{ reportTypeLabels[choice.value] }}<small :id="`report-help-${choice.value}`">{{ choice.help }}</small></span>
            </label>
          </fieldset>
          <CameraCapture v-if="cameraOpen && reportType" :category="cameraCategory" :report-type="reportType" @capture="closeCamera" @cancel="closeCamera()" />
          <form v-else-if="reportType" class="panel" novalidate @submit.prevent="saveDraft">
            <fieldset :disabled="busy">
              <DraftFields :form="draft" prefix="new" :report-type="reportType" />
              <section class="evidence-section" aria-labelledby="new-photos-heading">
                <h2 id="new-photos-heading" tabindex="-1">{{ reportType === 'parking' ? 'Два обязательных фото' : 'Три обязательных фото' }}</h2>
                <button v-if="isMobileDevice" id="open-camera" type="button" class="secondary" @click="openCamera()">Открыть камеру</button>
                <div class="evidence-grid">
                  <section v-for="category in photoCategories" :key="category.type" class="evidence-card" :aria-labelledby="`new-${category.type}-heading`">
                    <h3 :id="`new-${category.type}-heading`">{{ category.title }}</h3>
                    <p class="small muted">{{ category.help }}</p>
                    <template v-if="isMobileDevice">
                      <p v-if="photos[category.type]" class="small" role="status">Фото снято.</p>
                      <button v-if="photos[category.type]" type="button" class="secondary" :aria-label="'Переснять ' + category.action" @click="openCamera(category.type)">Переснять</button>
                    </template>
                    <PhotoPicker v-else :input-id="`new-photo-${category.type}`" :label="category.label" :file="photos[category.type]" @selected="setPhoto(category.type, $event)" />
                    <PlateRecognition v-if="category.type === 'plate' && photos.plate" :key="platePhotoRevision" :file="photos.plate" :plate-value="draft.plate_raw" :region="plateRegion" @recognized="draft.plate_raw = $event" />
                  </section>
                </div>
                <p class="small muted">JPEG или PNG до 8 МиБ на снимок. Фото загрузятся при сохранении.</p>
              </section>
              <p v-if="error" id="save-draft-error" class="message error" role="alert">{{ error }}</p>
              <button class="primary" type="submit" :aria-describedby="error ? 'save-draft-error' : undefined">{{ busy ? 'Сохраняем…' : 'Сохранить черновик' }}</button>
              <p v-if="savingPhoto" role="status">{{ savingPhoto }}</p>
            </fieldset>
          </form>
          <p class="muted small">Сохранение черновика не отправляет обращение в МВД.</p>
        </section>

        <section v-else-if="isDetail" class="content-narrow" aria-labelledby="detail-heading">
          <a href="/cases" class="back-link" @click.prevent="go('/cases')">← Мои черновики</a>
          <p v-if="selected" class="eyebrow">{{ reportLabel(selected.report_type) }}</p>
          <h1 id="detail-heading">{{ selected?.status === 'draft' ? 'Ваш черновик' : 'Ваше обращение' }}</h1>
          <p v-if="loading" role="status">Загружаем карточку…</p>
          <template v-else-if="selected">
            <form v-if="editing" class="panel" @submit.prevent="saveEdits">
              <h2>Редактирование черновика</h2>
              <fieldset :disabled="busy">
                <DraftFields :form="edit" prefix="edit" :report-type="selected.report_type" />
                <div v-if="editConflict" class="message info" role="status">
                  <p>Черновик изменился в другой вкладке. Ваши правки сохранены в форме, но не записаны на сервер. Для продолжения загрузите актуальную версию; это сбросит введённые правки.</p>
                  <button type="button" class="secondary" @click="loadPage()">Загрузить актуальную версию и сбросить правки</button>
                </div>
                <div class="action-row">
                  <button type="submit" class="primary" :disabled="editConflict">{{ busy ? 'Сохраняем…' : 'Сохранить изменения' }}</button>
                  <button type="button" class="secondary" @click="editing = false; error = ''">Отменить редактирование</button>
                </div>
              </fieldset>
            </form>
            <article v-else class="panel">
              <div class="case-top">
                <span class="badge">{{ caseStatus(selected.status) }}</span>
                <div class="action-row">
                  <template v-if="selected.status === 'draft'">
                    <a class="primary button-link" href="#evidence-heading" @click.prevent="focusPhotos">{{ hasRequiredPhotos(selected) ? 'Посмотреть фото' : 'Добавить фото' }}</a>
                    <button type="button" class="secondary" :disabled="busy" @click="startEditing">Редактировать черновик</button>
                  </template>
                  <a v-if="['draft', 'ready', 'submitted_by_user', 'external_response_recorded'].includes(selected.status)" class="secondary button-link" href="#submission-heading" @click.prevent="focusSubmission">К сообщению в Госавтоинспекцию</a>
                </div>
              </div>
              <dl class="details">
                <dt>Госномер</dt><dd class="plate">{{ selected.plate_raw }}</dd>
                <dt>Адрес наблюдения</dt><dd>{{ selected.address_raw }}</dd>
                <dt v-if="selected.latitude != null && selected.longitude != null">Координаты, добавленные вами</dt>
                <dd v-if="selected.latitude != null && selected.longitude != null">{{ selected.latitude }}, {{ selected.longitude }}</dd>
                <dt>Дата и время наблюдения</dt><dd>{{ formatTime(selected.captured_at) }}</dd>
                <dt>Ваше описание</dt><dd class="preserve-space">{{ selected.narrative || 'Описание не добавлено' }}</dd>
                <dt>Сохранён</dt><dd>{{ formatTime(selected.created_at) }}</dd>
              </dl>
            </article>
            <EvidencePanel v-if="!editing" :key="selected.id" :item="selected" :pending="pendingPhotos?.id === selected.id ? pendingPhotos.files : undefined" :disabled="busy" @busy="busy = $event" @updated="applyCase" @failure="previewFailure" />
            <SubmissionPanel v-if="!editing" :key="`${selected.id}:${selected.revision}`" :item="selected" :disabled="busy" @busy="busy = $event" @updated="applySubmission" @failure="previewFailure" @refresh="loadPage()" />
          </template>
          <button v-if="error && !editing" type="button" class="secondary" @click="loadPage()">Повторить загрузку</button>
        </section>

        <CaseList v-else :drafts="drafts" :loading="loading" :error="error" :next-offset="nextOffset" @navigate="go" @load="loadPage" />
      </template>
    </template>
  </main>
  <footer>ЧужоеМесто · Личные черновики сообщений о предполагаемых нарушениях</footer>
</template>

<style scoped>
.report-types { margin-bottom: 20px; }
.report-types legend { padding: 0 5px; font-weight: 700; }
.report-option { display: flex; align-items: flex-start; gap: 10px; cursor: pointer; }
.report-option:last-child { margin-bottom: 0; }
.report-option input { flex: none; width: auto; padding: 0; margin: 3px 0 0; accent-color: #21584f; }
.report-option small { display: block; color: #526966; font-size: 13px; font-weight: 400; }
</style>
