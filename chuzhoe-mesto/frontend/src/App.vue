<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ApiError, request, type CaseDraft, type User } from './api'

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
const draft = reactive({ plate_raw: '', address_raw: '', captured_at: localNow(), narrative: '' })
const isRegister = computed(() => path.value === '/register')
const isNew = computed(() => path.value === '/new')
const isDetail = computed(() => /^\/cases\/[^/]+$/.test(path.value))
let navigation = 0

function clearPrivateState() {
  drafts.value = []
  selected.value = null
  nextOffset.value = null
  Object.assign(draft, { plate_raw: '', address_raw: '', captured_at: localNow(), narrative: '' })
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
  busy.value = true
  error.value = ''
  try {
    const result = await request<{ case: CaseDraft }>('/cases', {
      ...draft,
      captured_at: new Date(draft.captured_at).toISOString(),
    })
    Object.assign(draft, { plate_raw: '', address_raw: '', captured_at: localNow(), narrative: '' })
    navigation++
    loading.value = false
    window.history.pushState({}, '', `/cases/${encodeURIComponent(result.case.id)}`)
    path.value = window.location.pathname
    selected.value = result.case
    notice.value = 'Черновик сохранён в вашем личном кабинете.'
  } catch (reason) {
    showError(reason)
  } finally {
    busy.value = false
  }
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
              <label for="plate">Госномер, указанный вами
                <input id="plate" v-model="draft.plate_raw" name="plate_raw" required maxlength="20" autocomplete="off" spellcheck="false" />
              </label>
              <label for="address">Адрес наблюдения
                <textarea id="address" v-model="draft.address_raw" name="address_raw" required maxlength="500" rows="2"></textarea>
              </label>
              <label for="captured-at">Дата и время наблюдения
                <input id="captured-at" v-model="draft.captured_at" name="captured_at" type="datetime-local" required aria-describedby="time-help" />
              </label>
              <p id="time-help" class="field-help">Время в часовом поясе вашего устройства.</p>
              <label for="narrative">Что вы наблюдали <span class="optional">(необязательно)</span>
                <textarea id="narrative" v-model="draft.narrative" name="narrative" maxlength="4000" rows="5" aria-describedby="narrative-help"></textarea>
              </label>
              <p id="narrative-help" class="field-help">Укажите только проверенные вами сведения. Не добавляйте лишние персональные данные.</p>
              <button class="primary" type="submit">{{ busy ? 'Сохраняем…' : 'Сохранить черновик' }}</button>
            </fieldset>
          </form>
          <p class="muted small">Сохранение черновика не отправляет обращение в МВД.</p>
        </section>

        <section v-else-if="isDetail" class="content-narrow" aria-labelledby="detail-heading">
          <a href="/cases" class="back-link" @click.prevent="go('/cases')">← Мои черновики</a>
          <p class="eyebrow">Сообщение о предполагаемом нарушении</p>
          <h1 id="detail-heading">Ваш черновик</h1>
          <p v-if="loading" role="status">Загружаем черновик…</p>
          <article v-else-if="selected" class="panel">
            <span class="badge">Черновик</span>
            <dl class="details">
              <dt>Госномер, указанный вами</dt><dd class="plate">{{ selected.plate_raw }}</dd>
              <dt>Адрес наблюдения</dt><dd>{{ selected.address_raw }}</dd>
              <dt>Дата и время наблюдения</dt><dd>{{ formatTime(selected.captured_at) }}</dd>
              <dt>Ваше описание</dt><dd class="preserve-space">{{ selected.narrative || 'Описание не добавлено' }}</dd>
              <dt>Сохранён</dt><dd>{{ formatTime(selected.created_at) }}</dd>
            </dl>
          </article>
          <button v-if="error" type="button" class="secondary" @click="loadPage()">Повторить загрузку</button>
          <aside class="message info">Это личный черновик. Фотографии, редактирование и подготовка пакета обращения появятся на следующих этапах. Обращение не отправлено.</aside>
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
                <div class="case-top"><span class="plate">{{ item.plate_raw }}</span><span class="badge">Черновик</span></div>
                <h2>{{ item.address_raw }}</h2>
                <p class="muted">Наблюдение: {{ formatTime(item.captured_at) }}</p>
                <span class="card-action">Открыть черновик <span aria-hidden="true">→</span></span>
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
