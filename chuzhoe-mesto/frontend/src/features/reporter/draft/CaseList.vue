<script setup lang="ts">
import type { CaseDraft } from '../types'
import { caseStatus, formatTime, reportLabel } from './presentation'

defineProps<{ drafts: CaseDraft[]; loading: boolean; error: string; nextOffset: number | null }>()
const emit = defineEmits<{ navigate: [destination: string]; load: [append: boolean] }>()
</script>

<template>
  <section aria-labelledby="cases-heading">
    <div class="section-heading">
      <div><p class="eyebrow">Личный кабинет</p><h1 id="cases-heading">Мои черновики</h1><p class="muted">Здесь отображаются только ваши записи.</p></div>
      <a href="/new" class="primary button-link" @click.prevent="emit('navigate', '/new')">Создать черновик</a>
    </div>
    <p v-if="loading && !drafts.length" class="panel" role="status">Загружаем черновики…</p>
    <div v-else-if="!drafts.length && !error" class="panel empty-state">
      <span class="empty-mark" aria-hidden="true">+</span>
      <h2>Пока нет черновиков</h2><p class="muted">Выберите вид обращения, чтобы создать черновик.</p>
      <a href="/new" @click.prevent="emit('navigate', '/new')">Создать первый черновик →</a>
    </div>
    <ul v-else class="case-list">
      <li v-for="item in drafts" :key="item.id">
        <a :href="`/cases/${item.id}`" class="panel case-card" @click.prevent="emit('navigate', `/cases/${item.id}`)">
          <div class="case-top"><span class="plate">{{ item.plate_raw }}</span><span class="badge">{{ caseStatus(item.status) }}</span></div>
          <h2>{{ item.address_raw }}</h2>
          <p class="muted">{{ reportLabel(item.report_type) }} · {{ formatTime(item.captured_at) }}</p>
          <span class="card-action">{{ item.status === 'draft' ? 'Открыть черновик' : 'Открыть обращение' }} <span aria-hidden="true">→</span></span>
        </a>
      </li>
    </ul>
    <div class="list-actions">
      <button v-if="error" type="button" class="secondary" :disabled="loading" @click="emit('load', false)">Повторить загрузку</button>
      <button v-else-if="nextOffset !== null" type="button" class="secondary" :disabled="loading" @click="emit('load', true)">{{ loading ? 'Загружаем…' : 'Показать ещё' }}</button>
    </div>
  </section>
</template>
