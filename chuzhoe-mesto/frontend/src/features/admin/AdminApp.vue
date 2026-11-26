<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ApiError, request } from '../../shared/api'
import type { User } from '../auth/types'
import AdminSearch from './AdminSearch.vue'
import StatisticsReport, { type Statistics } from './StatisticsReport.vue'

type Access = 'checking' | 'login' | 'admin' | 'denied' | 'disabled' | 'failed'

const access = ref<Access>('checking')
const section = ref<'statistics' | 'search'>('statistics')
const busy = ref(false)
const error = ref('')
const email = ref('')
const password = ref('')
const defaultFilters = () => ({
  from: utcDate(-6),
  to: utcDate(0),
  reason: '',
  address: '',
  latitude: '',
  longitude: '',
  radius: '',
})
const filters = reactive(defaultFilters())
const hasRadius = computed(() => [filters.latitude, filters.longitude, filters.radius].some(value => value !== ''))
const report = ref<{ statistics: Statistics; from: string; to: string }>()

function utcDate(offset: number) {
  const day = new Date()
  day.setUTCDate(day.getUTCDate() + offset)
  return day.toISOString().slice(0, 10)
}

function message(reason: unknown) {
  return reason instanceof Error ? reason.message : 'Произошла ошибка. Попробуйте снова.'
}

function handleAccessFailure(reason: unknown, expired = false) {
  error.value = ''
  if (reason instanceof ApiError) {
    if ([401, 403, 404].includes(reason.status)) {
      report.value = undefined
      Object.assign(filters, defaultFilters())
    }
    switch (reason.status) {
      case 401:
        access.value = 'login'
        if (expired) error.value = 'Сессия завершилась. Войдите снова.'
        return true
      case 403:
        access.value = 'denied'
        return true
      case 404:
        access.value = 'disabled'
        return true
    }
  }
  error.value = message(reason)
  return false
}

async function checkAccess() {
  access.value = 'checking'
  error.value = ''
  try {
    await request<{ user: User }>('/admin/me')
    access.value = 'admin'
  } catch (reason) {
    if (!handleAccessFailure(reason)) access.value = 'failed'
  }
}

async function signIn() {
  busy.value = true
  error.value = ''
  try {
    await request('/auth/login', { email: email.value, password: password.value })
    await checkAccess()
  } catch (reason) {
    error.value = message(reason)
  } finally {
    password.value = ''
    busy.value = false
  }
}

async function signOut() {
  busy.value = true
  error.value = ''
  report.value = undefined
  try {
    await request('/auth/logout', undefined, 'POST')
    access.value = 'login'
    section.value = 'statistics'
    email.value = ''
    Object.assign(filters, defaultFilters())
  } catch (reason) {
    handleAccessFailure(reason)
  } finally {
    busy.value = false
  }
}

async function loadReport() {
  const { from, to, reason, address, latitude, longitude, radius } = filters
  error.value = ''
  report.value = undefined
  if (from > to || Date.parse(to) - Date.parse(from) >= 366 * 24 * 60 * 60 * 1000) {
    error.value = 'Укажите период до 366 дней. Дата окончания должна быть не раньше даты начала.'
    return
  }
  if ([...reason.trim()].length < 10) {
    error.value = 'Опишите цель запроса минимум десятью символами.'
    return
  }
  busy.value = true
  try {
    const result = await request<{ statistics: Statistics }>('/admin/statistics', {
      from,
      to,
      reason: reason.trim(),
      ...(address.trim() && { address: address.trim() }),
      ...(hasRadius.value && { latitude: Number(latitude), longitude: Number(longitude), radius_m: Number(radius) }),
    })
    report.value = { ...result, from, to }
  } catch (reason) {
    handleAccessFailure(reason, true)
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  document.title = 'Админка · ЧужоеМесто'
  void checkAccess()
})
</script>

<template>
  <a class="skip-link" href="#admin-main">Перейти к содержимому</a>
  <header class="site-header">
    <a class="brand" href="/"><span class="brand-symbol" aria-hidden="true">М</span>ЧужоеМесто</a>
    <nav aria-label="Кабинет администратора">
      <a href="/cases">Мои черновики</a>
      <button v-if="access === 'admin'" type="button" class="text-button" :disabled="busy" @click="signOut">Выйти</button>
    </nav>
  </header>

  <main id="admin-main" tabindex="-1" :aria-busy="busy || access === 'checking'">
    <h1>{{ access === 'admin' && section === 'search' ? 'Поиск' : 'Статистика' }}</h1>
    <p v-if="access === 'checking'" class="panel" role="status">Проверяем доступ…</p>
    <template v-else>
      <p v-if="error" class="message error" role="alert">{{ error }}</p>
      <div v-if="access === 'failed'" class="panel">
        <button type="button" class="secondary" @click="checkAccess">Повторить проверку доступа</button>
      </div>
      <p v-else-if="access === 'disabled'" class="panel" role="status">Админка недоступна.</p>
      <section v-else-if="access === 'login' || access === 'denied'" class="panel admin-login" aria-labelledby="admin-login-heading">
        <h2 id="admin-login-heading">Вход в кабинет администратора</h2>
        <p v-if="access === 'denied'" class="message error" role="alert">У этой учётной записи нет доступа к админке. Войдите с учётной записью администратора.</p>
        <form @submit.prevent="signIn">
          <fieldset :disabled="busy">
            <label for="admin-email">Электронная почта
              <input id="admin-email" v-model="email" type="email" name="email" autocomplete="username" required maxlength="254" />
            </label>
            <label for="admin-password">Пароль
              <input id="admin-password" v-model="password" type="password" name="password" autocomplete="current-password" required maxlength="128" />
            </label>
            <button class="primary" type="submit">{{ busy ? 'Входим…' : 'Войти' }}</button>
          </fieldset>
        </form>
      </section>
      <template v-else-if="access === 'admin'">
        <nav class="admin-sections" aria-label="Разделы админки">
          <button type="button" :class="section === 'statistics' ? 'primary' : 'secondary'" :aria-pressed="section === 'statistics'" :disabled="busy" @click="section = 'statistics'">Статистика</button>
          <button type="button" :class="section === 'search' ? 'primary' : 'secondary'" :aria-pressed="section === 'search'" :disabled="busy" @click="section = 'search'">Поиск</button>
        </nav>
        <AdminSearch v-if="section === 'search'" :busy="busy" @busy="busy = $event" @access-failure="handleAccessFailure($event, true)" />
        <template v-else>
          <section class="panel" aria-labelledby="admin-filters-heading">
            <h2 id="admin-filters-heading">Параметры отчёта</h2>
            <p class="muted">Период считается по дате создания записи в UTC. Обе даты включены.</p>
            <form @submit.prevent="loadReport">
              <fieldset :disabled="busy">
                <div class="admin-fields admin-dates">
                  <label for="stats-from">С
                    <input id="stats-from" v-model="filters.from" type="date" name="from" required />
                  </label>
                  <label for="stats-to">По
                    <input id="stats-to" v-model="filters.to" type="date" name="to" :min="filters.from" required />
                  </label>
                </div>
                <label for="stats-address">Адрес <span class="optional">(необязательно)</span>
                  <input id="stats-address" v-model="filters.address" name="address" minlength="3" maxlength="120" aria-describedby="stats-address-help" />
                </label>
                <p id="stats-address-help" class="field-help">Можно указать часть адреса, например улицу. При заданном радиусе запись должна соответствовать обоим фильтрам.</p>
                <fieldset class="admin-radius" aria-describedby="stats-radius-help">
                  <legend>Радиус вокруг точки <span class="optional">(необязательно)</span></legend>
                  <p id="stats-radius-help" class="muted">Укажите координаты центра и радиус в метрах. Фильтр учитывает только записи с координатами.</p>
                  <div class="admin-fields">
                    <label for="stats-latitude">Широта
                      <input id="stats-latitude" v-model="filters.latitude" type="number" name="latitude" step="any" min="-90" max="90" :required="hasRadius" />
                    </label>
                    <label for="stats-longitude">Долгота
                      <input id="stats-longitude" v-model="filters.longitude" type="number" name="longitude" step="any" min="-180" max="180" :required="hasRadius" />
                    </label>
                    <label for="stats-radius">Радиус, м
                      <input id="stats-radius" v-model="filters.radius" type="number" name="radius_m" step="1" min="100" max="100000" :required="hasRadius" />
                    </label>
                  </div>
                </fieldset>
                <label for="stats-reason">Цель запроса
                  <input id="stats-reason" v-model="filters.reason" name="reason" required minlength="10" maxlength="250" aria-describedby="stats-reason-help" />
                </label>
                <p id="stats-reason-help" class="field-help">От 10 до 250 символов. Цель сохраняется в журнале доступа. Не указывайте личные данные.</p>
                <button type="submit" class="primary">{{ busy ? 'Подождите…' : 'Построить отчёт' }}</button>
              </fieldset>
            </form>
          </section>
          <p v-if="busy" class="admin-progress" role="status">Загружаем статистику…</p>
          <StatisticsReport v-if="report" v-bind="report" />
        </template>
      </template>
    </template>
  </main>
</template>

<style scoped>
.admin-sections { margin-bottom: 22px; flex-wrap: wrap; }
.admin-login { max-width: 480px; }
.admin-fields { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0 20px; }
.admin-dates { grid-template-columns: repeat(2, minmax(0, 1fr)); max-width: 660px; }
.admin-radius { margin: 26px 0 8px; }
.admin-radius legend { padding: 0; font-weight: 650; }
.admin-radius p { margin: 6px 0 16px; font-size: 14px; }
.admin-progress { margin-top: 24px; }
@media (max-width: 580px) {
  .admin-fields { grid-template-columns: 1fr; }
}
</style>
