<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ApiError, request, uploadPhoto, type CaseDraft, type PhotoCategory, type User } from './api'
import DraftFields, { type DraftForm } from './features/reporter/DraftFields.vue'
import EvidencePanel from './features/reporter/EvidencePanel.vue'
import PhotoPicker from './features/reporter/PhotoPicker.vue'
import SubmissionPanel from './features/reporter/SubmissionPanel.vue'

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
const credentials = reactive({ email: '', password: '', display_name: '' })
const localNow = () => {
  const now = new Date()
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}
const emptyForm = (): DraftForm => ({ plate_raw: '', address_raw: '', captured_at: localNow(), narrative: '', latitude: null, longitude: null })
const draft = reactive<DraftForm>(emptyForm())
const photos = reactive<Record<PhotoCategory, File | null>>({ wide: null, plate: null })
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

function clearPrivateState() {
  drafts.value = []
  selected.value = null
  nextOffset.value = null
  editing.value = false
  editConflict.value = false
  Object.assign(edit, emptyForm())
  Object.assign(draft, emptyForm())
  photos.wide = photos.plate = null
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
  if (busy.value) return
  if (!photos.wide || !photos.plate) {
    error.value = 'Добавьте общий план и фото госномера.'
    return
  }
  const files: Partial<Record<PhotoCategory, File>> = { wide: photos.wide, plate: photos.plate }
  const current = navigation
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const result = await request<{ case: CaseDraft }>('/cases', {
      ...draft,
      captured_at: new Date(draft.captured_at).toISOString(),
    })
    let item = result.case
    if (current !== navigation) return
    Object.assign(draft, emptyForm())
    photos.wide = photos.plate = null
    let uploadError: unknown
    try {
      for (const category of ['wide', 'plate'] as const) {
        savingPhoto.value = category === 'wide' ? 'Загружаем общий план…' : 'Загружаем фото госномера…'
        item = await uploadPhoto(item, category, files[category]!)
        delete files[category]
      }
    } catch (reason) {
      uploadError = reason
    }
    if (current !== navigation) return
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

function caseStatus(status: string) {
  switch (status) {
    case 'draft': return 'Черновик'
    case 'ready': return 'Пакет готов'
    case 'submitted_by_user': return 'Отправка отмечена'
    case 'external_response_recorded': return 'Получение ответа отмечено'
    case 'archived': return 'В архиве'
    default: return 'Статус недоступен'
  }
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

function formatTime(value: string) {
  return new Date(value).toLocaleString('ru-RU', { dateStyle: 'medium', timeStyle: 'short' })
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
      <div v-if="error" class="message error" role="alert">{{ error }}</div>
      <div v-if="notice" class="message success" role="status">{{ notice }}</div>

      <section v-if="!user" class="auth-layout" aria-labelledby="auth-heading">
        <div class="intro">
          <p class="eyebrow">Внимание к доступной среде</p>
          <h1>Сначала —<br />точные факты.</h1>
          <p class="lead">Сохраните личный черновик сообщения о предполагаемом нарушении на парковке для людей с инвалидностью.</p>
          <p class="muted">Данные доступны только вам и уполномоченным сотрудникам в рамках их полномочий. Решение о наличии нарушения принимает уполномоченный орган.</p>
        </div>
        <div class="panel auth-panel">
          <h2 id="auth-heading">{{ isRegister ? 'Создать аккаунт' : 'Войти в кабинет' }}</h2>
          <p class="muted">{{ isRegister ? 'Аккаунт нужен для сохранения личных черновиков.' : 'Продолжите работу со своими черновиками.' }}</p>
          <form @submit.prevent="authenticate">
            <fieldset :disabled="busy">
              <label v-if="isRegister" for="display-name">Как к вам обращаться
                <input id="display-name" v-model="credentials.display_name" name="display_name" autocomplete="nickname" required maxlength="100" />
              </label>
              <label for="email">Электронная почта
                <input id="email" v-model="credentials.email" name="email" type="email" autocomplete="username" required maxlength="254" />
              </label>
              <label for="password">Пароль
                <input id="password" v-model="credentials.password" name="password" type="password" :autocomplete="isRegister ? 'new-password' : 'current-password'" required :minlength="isRegister ? 12 : undefined" maxlength="128" :aria-describedby="isRegister ? 'password-help' : undefined" />
              </label>
              <p v-if="isRegister" id="password-help" class="field-help">От 12 до 128 символов.</p>
              <button type="submit" class="primary full">{{ busy ? 'Подождите…' : isRegister ? 'Зарегистрироваться' : 'Войти' }}</button>
            </fieldset>
          </form>
          <p class="auth-switch">{{ isRegister ? 'Уже есть аккаунт?' : 'Первый раз здесь?' }} <a :href="isRegister ? '/login' : '/register'" @click.prevent="go(isRegister ? '/login' : '/register')">{{ isRegister ? 'Войти' : 'Создать аккаунт' }}</a></p>
        </div>
      </section>

      <template v-else>
        <section v-if="isNew" class="content-narrow" aria-labelledby="new-heading">
          <a href="/cases" class="back-link" @click.prevent="go('/cases')">← Мои черновики</a>
          <p class="eyebrow">Личная запись</p>
          <h1 id="new-heading">Новый черновик</h1>
          <p class="lead">Опишите наблюдаемые факты. Госномер вводится вручную; проверьте каждый символ.</p>
          <form class="panel" @submit.prevent="saveDraft">
            <fieldset :disabled="busy">
              <DraftFields :form="draft" prefix="new" />
              <section class="evidence-section" aria-labelledby="new-photos-heading">
                <h2 id="new-photos-heading">Два обязательных фото</h2>
                <div class="evidence-grid">
                  <section class="evidence-card" aria-labelledby="new-wide-heading">
                    <h3 id="new-wide-heading">Общий план</h3>
                    <p class="small muted">Автомобиль и знак или разметка места в одном кадре.</p>
                    <PhotoPicker input-id="new-photo-wide" label="Фото общего плана" camera-label="Сделать фото общего плана" :file="photos.wide" @selected="photos.wide = $event" />
                  </section>
                  <section class="evidence-card" aria-labelledby="new-plate-heading">
                    <h3 id="new-plate-heading">Госномер крупным планом</h3>
                    <p class="small muted">Проверьте, что номер читается и совпадает с введённым.</p>
                    <PhotoPicker input-id="new-photo-plate" label="Фото госномера" camera-label="Сделать фото госномера" :file="photos.plate" plate-recognition :plate-value="draft.plate_raw" @selected="photos.plate = $event" @recognized="draft.plate_raw = $event" />
                  </section>
                </div>
                <p class="field-help">JPEG или PNG до 8 МиБ на снимок. Фото загрузятся при сохранении.</p>
              </section>
              <button class="primary" type="submit">{{ busy ? 'Сохраняем…' : 'Сохранить черновик' }}</button>
            </fieldset>
          </form>
          <p v-if="savingPhoto" role="status">{{ savingPhoto }}</p>
          <p class="muted small">Сохранение черновика не отправляет обращение в МВД.</p>
        </section>

        <section v-else-if="isDetail" class="content-narrow" aria-labelledby="detail-heading">
          <a href="/cases" class="back-link" @click.prevent="go('/cases')">← Мои черновики</a>
          <p class="eyebrow">Сообщение о предполагаемом нарушении</p>
          <h1 id="detail-heading">{{ selected?.status === 'draft' ? 'Ваш черновик' : 'Ваше обращение' }}</h1>
          <p v-if="loading" role="status">Загружаем карточку…</p>
          <template v-else-if="selected">
            <form v-if="editing" class="panel" @submit.prevent="saveEdits">
              <h2>Редактирование черновика</h2>
              <fieldset :disabled="busy">
                <DraftFields :form="edit" prefix="edit" />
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
                    <a class="primary button-link" href="#evidence-heading" @click.prevent="focusPhotos">{{ (selected.evidence?.length ?? 0) < 2 ? 'Добавить фото' : 'Посмотреть фото' }}</a>
                    <button type="button" class="secondary" :disabled="busy" @click="startEditing">Редактировать черновик</button>
                  </template>
                  <a v-if="['draft', 'ready', 'submitted_by_user', 'external_response_recorded'].includes(selected.status)" class="secondary button-link" href="#submission-heading" @click.prevent="focusSubmission">К пакету обращения</a>
                </div>
              </div>
              <dl class="details">
                <dt>Госномер, указанный вами</dt><dd class="plate">{{ selected.plate_raw }}</dd>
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

        <section v-else aria-labelledby="cases-heading">
          <div class="section-heading">
            <div><p class="eyebrow">Личный кабинет</p><h1 id="cases-heading">Мои черновики</h1><p class="muted">Здесь отображаются только ваши записи.</p></div>
            <a href="/new" class="primary button-link" @click.prevent="go('/new')">Создать черновик</a>
          </div>
          <p v-if="loading && !drafts.length" class="panel" role="status">Загружаем черновики…</p>
          <div v-else-if="!drafts.length && !error" class="panel empty-state">
            <span class="empty-mark" aria-hidden="true">+</span>
            <h2>Пока нет черновиков</h2><p class="muted">Начните с места, времени и вручную указанного госномера.</p>
            <a href="/new" @click.prevent="go('/new')">Создать первый черновик →</a>
          </div>
          <ul v-else class="case-list">
            <li v-for="item in drafts" :key="item.id">
              <a :href="`/cases/${item.id}`" class="panel case-card" @click.prevent="go(`/cases/${item.id}`)">
                <div class="case-top"><span class="plate">{{ item.plate_raw }}</span><span class="badge">{{ caseStatus(item.status) }}</span></div>
                <h2>{{ item.address_raw }}</h2>
                <p class="muted">Наблюдение: {{ formatTime(item.captured_at) }}</p>
                <span class="card-action">{{ item.status === 'draft' ? 'Открыть черновик' : 'Открыть обращение' }} <span aria-hidden="true">→</span></span>
              </a>
            </li>
          </ul>
          <div class="list-actions">
            <button v-if="error" type="button" class="secondary" :disabled="loading" @click="loadPage()">Повторить загрузку</button>
            <button v-else-if="nextOffset !== null" type="button" class="secondary" :disabled="loading" @click="loadPage(true)">{{ loading ? 'Загружаем…' : 'Показать ещё' }}</button>
          </div>
        </section>
      </template>
    </template>
  </main>
  <footer>ЧужоеМесто · Личные черновики сообщений о предполагаемых нарушениях</footer>
</template>
