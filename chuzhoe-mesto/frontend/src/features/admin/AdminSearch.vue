<script setup lang="ts">
import { ref } from 'vue'
import { ApiError, request } from '../../shared/api'
import { statusLabels } from './StatisticsReport.vue'

interface SearchUser {
  id: string
  display_name: string
}

interface SearchCase {
  id: string
  creator_id: string
  creator_name: string
  plate: string
  status: string
  created_at: string
}

interface SearchResults {
  users: SearchUser[]
  cases: SearchCase[]
  users_truncated: boolean
  cases_truncated: boolean
}

const props = defineProps<{ busy: boolean }>()
const emit = defineEmits<{ busy: [value: boolean]; accessFailure: [reason: ApiError] }>()
const user = ref('')
const plate = ref('')
const reason = ref('')
const error = ref('')
const results = ref<SearchResults>()
const dates = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' })

async function search() {
  if (props.busy) return
  error.value = ''
  results.value = undefined

  const userQuery = user.value.trim()
  const plateQuery = plate.value.trim()
  const purpose = reason.value.trim()
  if (!userQuery && !plateQuery) {
    error.value = 'Введите имя, ID пользователя или госномер.'
    return
  }
  if (userQuery && [...userQuery].length < 3) {
    error.value = 'Введите минимум три символа имени или полный ID пользователя.'
    return
  }
  if (plateQuery && [...plateQuery.replace(/[\s-]/g, '')].length < 4) {
    error.value = 'Введите госномер целиком.'
    return
  }
  if ([...purpose].length < 10) {
    error.value = 'Опишите цель запроса минимум десятью символами.'
    return
  }

  emit('busy', true)
  try {
    results.value = await request<SearchResults>('/admin/search', {
      ...(userQuery && { user: userQuery }),
      ...(plateQuery && { plate: plateQuery }),
      reason: purpose,
    })
  } catch (failure) {
    if (failure instanceof ApiError && [401, 403, 404].includes(failure.status)) {
      emit('accessFailure', failure)
    } else {
      error.value = failure instanceof Error ? failure.message : 'Не удалось выполнить поиск. Попробуйте снова.'
    }
  } finally {
    emit('busy', false)
  }
}
</script>

<template>
  <section class="panel" aria-labelledby="admin-search-heading">
    <h2 id="admin-search-heading">Пользователи и обращения</h2>
    <form autocomplete="off" @submit.prevent="search">
      <fieldset :disabled="busy">
        <div class="search-fields">
          <label for="search-user">Имя или ID пользователя
            <input id="search-user" v-model="user" name="user" maxlength="100" aria-describedby="search-user-help" />
            <span id="search-user-help" class="input-help">Часть имени от трёх символов или полный UUID.</span>
          </label>
          <label for="search-plate">Госномер
            <input id="search-plate" v-model="plate" name="plate" minlength="4" maxlength="20" spellcheck="false" autocapitalize="characters" aria-describedby="search-plate-help" />
            <span id="search-plate-help" class="input-help">Введите номер целиком, включая регион, если он указан.</span>
          </label>
        </div>
        <label for="search-reason">Цель поиска
          <input id="search-reason" v-model="reason" name="reason" required minlength="10" maxlength="250" aria-describedby="search-reason-help" />
          <span id="search-reason-help" class="input-help">От 10 до 250 символов. Цель сохраняется в журнале доступа. Не указывайте личные данные.</span>
        </label>
        <button type="submit" class="primary">{{ busy ? 'Ищем…' : 'Найти' }}</button>
      </fieldset>
    </form>
  </section>

  <p v-if="error" class="message error search-feedback" role="alert">{{ error }}</p>
  <p v-if="busy" class="search-feedback" role="status">Загружаем результаты поиска…</p>
  <section v-if="results && !busy" class="search-feedback" aria-labelledby="admin-search-results">
    <h2 id="admin-search-results">Результаты поиска</h2>
    <p v-if="!results.users.length && !results.cases.length" class="panel" role="status">Совпадений не найдено.</p>
    <template v-else>
      <div v-if="results.users.length" class="search-group">
        <h3>Пользователи</h3>
        <p v-if="results.users_truncated" class="muted">Показаны первые результаты. Уточните имя или укажите полный ID.</p>
        <ul class="search-results">
          <li v-for="account in results.users" :key="account.id" class="panel search-result">
            <strong><bdi>{{ account.display_name }}</bdi></strong>
            <span class="input-help">ID пользователя</span>
            <code class="search-id" dir="ltr">{{ account.id }}</code>
          </li>
        </ul>
      </div>
      <div class="search-group">
        <h3>Обращения</h3>
        <p v-if="results.cases_truncated" class="muted">Показаны первые результаты. Уточните параметры поиска.</p>
        <p v-if="!results.cases.length" class="panel" role="status">По этим параметрам обращений нет.</p>
        <ul v-else class="search-results">
          <li v-for="entry in results.cases" :key="entry.id" class="panel search-result">
            <bdi class="plate">{{ entry.plate }}</bdi>
            <span class="input-help">Номер указан заявителем</span>
            <dl class="search-details">
              <div>
                <dt>Статус</dt>
                <dd>{{ statusLabels[entry.status] ?? entry.status }}</dd>
              </div>
              <div>
                <dt>Создано (UTC)</dt>
                <dd><time :datetime="entry.created_at">{{ dates.format(new Date(entry.created_at)) }}</time></dd>
              </div>
              <div>
                <dt>Заявитель</dt>
                <dd><bdi>{{ entry.creator_name }}</bdi></dd>
              </div>
              <div>
                <dt>ID пользователя</dt>
                <dd><code class="search-id" dir="ltr">{{ entry.creator_id }}</code></dd>
              </div>
            </dl>
          </li>
        </ul>
      </div>
    </template>
  </section>
</template>

<style scoped>
.search-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 20px; }
.input-help { display: block; margin-top: 6px; color: #526966; font-size: 13px; font-weight: 400; }
.search-feedback { margin-top: 28px; }
.search-group + .search-group { margin-top: 28px; }
.search-group h3 { margin: 0 0 12px; font-size: 17px; }
.search-results { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; list-style: none; margin: 0; padding: 0; }
.search-result { min-width: 0; padding: 18px; }
.search-result strong, .search-id { overflow-wrap: anywhere; }
.search-id { display: inline-block; max-width: 100%; color: #294d48; font-size: 13px; user-select: all; }
.plate { font-size: 25px; font-weight: 730; letter-spacing: .065em; font-variant-numeric: tabular-nums; }
.search-details { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px 16px; margin: 16px 0 0; }
.search-details dt { color: #526966; font-size: 12px; }
.search-details dd { margin: 3px 0 0; overflow-wrap: anywhere; font-size: 14px; }
@media (max-width: 700px) {
  .search-results, .search-fields { grid-template-columns: 1fr; }
}
@media (max-width: 425px) {
  .search-details { grid-template-columns: 1fr; }
}
</style>
