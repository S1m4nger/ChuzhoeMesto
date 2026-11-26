<script lang="ts">
export interface Statistics {
  registered_users: number
  active_reporters: number
  cases: number
  marked_vehicles: number
  sent_cases: number
  sent_vehicles: number
  addresses: number
  cases_with_coordinates: number
  by_status: Array<{ status: string; cases: number | null }>
  by_day: Array<{ date: string; cases: number | null; sent_cases: number | null }>
}

export const statusLabels: Record<string, string> = {
  draft: 'Черновик',
  ready: 'Пакет готов',
  submitted_by_user: 'Отправка отмечена',
  external_response_recorded: 'Получение ответа отмечено',
  archived: 'В архиве',
}
</script>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ statistics: Statistics; from: string; to: string }>()

const metrics = [
  { key: 'registered_users', label: 'Регистрации', help: 'За период по всему сервису' },
  { key: 'active_reporters', label: 'Пользователи с записями' },
  { key: 'cases', label: 'Созданные записи' },
  { key: 'marked_vehicles', label: 'Отмеченные машины', help: 'По уникальным госномерам' },
  { key: 'sent_cases', label: 'Записи с отметкой об отправке' },
  { key: 'sent_vehicles', label: 'Машины в отправленных записях', help: 'По уникальным госномерам' },
  { key: 'addresses', label: 'Уникальные адреса' },
  { key: 'cases_with_coordinates', label: 'Записи с координатами' },
] as const

const counts = new Intl.NumberFormat('ru-RU')
const dates = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeZone: 'UTC' })
const hasHiddenCounts = computed(() =>
  props.statistics.by_status.some(row => row.cases === null) ||
  props.statistics.by_day.some(row => row.cases === null || row.sent_cases === null),
)

function count(value: number | null) {
  return value === null ? 'Скрыто' : counts.format(value)
}
</script>

<template>
  <section class="admin-results" aria-labelledby="admin-results-heading">
    <h2 id="admin-results-heading">Результаты отчёта</h2>
    <p class="muted" role="status">Период {{ dates.format(new Date(from)) }} — {{ dates.format(new Date(to)) }}.</p>
    <dl class="admin-metrics">
      <div v-for="metric in metrics" :key="metric.key" class="panel admin-metric">
        <dt>{{ metric.label }}</dt>
        <dd>{{ count(statistics[metric.key]) }}</dd>
        <dd v-if="'help' in metric" class="muted admin-metric-help">{{ metric.help }}</dd>
      </div>
    </dl>
    <p class="muted">Отправка учитывается по отметкам пользователей.</p>
    <p v-if="statistics.cases === 0" class="panel" role="status">За выбранный период по этим фильтрам записей нет.</p>
    <template v-else>
      <p v-if="hasHiddenCounts" class="muted">Часть значений в таблицах скрыта для защиты приватности.</p>
      <div class="admin-breakdown">
        <div class="panel admin-table-panel">
          <table>
            <caption>По текущему статусу</caption>
            <thead><tr><th scope="col">Статус</th><th scope="col">Записи</th></tr></thead>
            <tbody>
              <tr v-for="row in statistics.by_status" :key="row.status">
                <th scope="row">{{ statusLabels[row.status] ?? row.status }}</th>
                <td>{{ count(row.cases) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="panel admin-table-panel">
          <table>
            <caption>По дням создания записей</caption>
            <thead><tr><th scope="col">Дата</th><th scope="col">Созданы</th><th scope="col">Отмечены отправленными</th></tr></thead>
            <tbody>
              <tr v-for="row in statistics.by_day" :key="row.date">
                <th scope="row">{{ dates.format(new Date(row.date)) }}</th>
                <td>{{ count(row.cases) }}</td>
                <td>{{ count(row.sent_cases) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
.admin-results { margin-top: 38px; }
.admin-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; margin: 0 0 16px; }
.admin-metric { padding: 18px; }
.admin-metric dt { font-size: 14px; font-weight: 600; }
.admin-metric dd { margin: 8px 0 0; font-size: 26px; font-weight: 700; line-height: 1.2; }
.admin-metric .admin-metric-help { font-size: 13px; font-weight: 400; line-height: 1.55; }
.admin-breakdown { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 14px; align-items: start; }
.admin-table-panel { padding: 18px; }
table { width: 100%; border-collapse: collapse; font-size: 14px; }
caption { text-align: left; font-weight: 650; font-size: 18px; margin-bottom: 12px; }
th, td { text-align: left; vertical-align: top; padding: 9px 6px; border-bottom: 1px solid #dce3da; }
tbody th { font-weight: 400; }
td { font-variant-numeric: tabular-nums; }
@media (max-width: 820px) {
  .admin-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .admin-breakdown { grid-template-columns: 1fr; }
}
@media (max-width: 400px) {
  .admin-metric, .admin-table-panel { padding: 12px; }
  table { font-size: 13px; }
}
</style>
