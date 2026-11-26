<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { ApiError, request } from '../../../shared/api'
import type { CaseDraft } from '../types'
import { requestPackage } from './api'

type Preview = { text: string; missing: string[]; revision: number }
type Outcome = 'submitted_by_user' | 'external_response_recorded'

const props = defineProps<{ item: CaseDraft; disabled: boolean }>()
const emit = defineEmits<{ updated: [item: CaseDraft, notice: string]; failure: [reason: unknown]; busy: [value: boolean]; refresh: [] }>()

const officialPortal = 'https://госавтоинспекция.рф/request_main'
const preview = ref<Preview>()
const textForCopy = ref<HTMLTextAreaElement>()
const copyFeedback = ref('')
const confirmed = ref(false)
const action = ref<'preview' | 'finalize' | 'download' | 'outcome'>()
const error = ref('')
const stale = ref(false)
const outcome = ref<Outcome>()
const canDownload = computed(() => ['ready', 'submitted_by_user', 'external_response_recorded'].includes(props.item.status))
const casePath = () => `/cases/${encodeURIComponent(props.item.id)}`
let active = true
let download: AbortController | undefined

onUnmounted(() => {
  active = false
  download?.abort()
  if (action.value) emit('busy', false)
})

function report(reason: unknown, mutation = false) {
  if (!active) return
  if (reason instanceof ApiError && reason.status === 401) {
    emit('failure', reason)
    return
  }
  stale.value = mutation && reason instanceof ApiError && reason.status === 409
  error.value = reason instanceof Error ? reason.message : 'Не удалось выполнить действие.'
}

async function run(kind: NonNullable<typeof action.value>, handle: () => Promise<void>, mutation = false) {
  if (props.disabled || action.value) return
  action.value = kind
  error.value = ''
  stale.value = false
  emit('busy', true)
  try {
    await handle()
  } catch (reason) {
    report(reason, mutation)
  } finally {
    action.value = undefined
    if (active) emit('busy', false)
  }
}

function review() {
  void run('preview', async () => {
    preview.value = undefined
    copyFeedback.value = ''
    confirmed.value = false
    const result = await request<Preview>(`${casePath()}/submission-preview`)
    if (!active) return
    if (result.revision !== props.item.revision) {
      stale.value = true
      error.value = 'Обращение изменилось. Обновите карточку перед проверкой.'
      return
    }
    preview.value = result
  })
}

async function copyText() {
  const text = preview.value?.text
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    if (active) copyFeedback.value = 'Текст скопирован.'
  } catch {
    if (!active) return
    textForCopy.value?.focus()
    textForCopy.value?.select()
    copyFeedback.value = 'Текст выделен. Скопируйте его через меню браузера или сочетанием клавиш.'
  }
}

function finalize() {
  if (!preview.value || preview.value.missing.length || !confirmed.value || stale.value) return
  const revision = preview.value.revision
  void run('finalize', async () => {
    const { case: item } = await request<{ case: CaseDraft }>(`${casePath()}/finalize`, {
      revision, confirmed: true,
    })
    if (active) emit('updated', item, 'Пакет обращения готов к скачиванию.')
  }, true)
}

function saveOutcome() {
  const status = outcome.value
  if (!status || stale.value) return
  void run('outcome', async () => {
    const { case: item } = await request<{ case: CaseDraft }>(`${casePath()}/submission-status`, {
      revision: props.item.revision, status,
    })
    if (active) emit('updated', item, status === 'submitted_by_user'
      ? 'Отметка об отправке сохранена.'
      : 'Отметка о получении ответа сохранена.')
  }, true)
}

function downloadPackage() {
  void run('download', async () => {
    download = new AbortController()
    const blob = await requestPackage(props.item.id, download.signal)
    if (!active) return
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'paket-obrashcheniya.zip'
    try {
      document.body.append(link)
      link.click()
    } finally {
      link.remove()
      // Safari can start the download after the click callback returns.
      window.setTimeout(() => URL.revokeObjectURL(url), 30_000)
    }
  })
}
</script>

<template>
  <section v-if="item.status === 'draft' || canDownload" class="panel submission-panel" aria-labelledby="submission-heading">
    <h2 id="submission-heading" tabindex="-1">Сообщение в Госавтоинспекцию</h2>
    <p v-if="error" class="message error" role="alert">{{ error }}</p>
    <button v-if="stale" type="button" class="secondary" :disabled="disabled" @click="emit('refresh')">Обновить карточку</button>

    <template v-if="item.status === 'draft'">
      <p class="muted">Сверьте госномер, место и время. {{ item.report_type === 'parking'
        ? 'Проверьте, что на общем плане видны автомобиль, его положение и обстановка вокруг.'
        : 'Проверьте, что на общем плане видны автомобиль и знак парковки с табличкой «Инвалиды».' }} После подтверждения редактирование закроется.</p>
      <button v-if="!preview" type="button" class="primary" :disabled="disabled || stale" @click="review">
        {{ action === 'preview' ? 'Проверяем…' : 'Проверить сообщение' }}
      </button>
      <template v-else>
        <h3>Текст сообщения о парковке</h3>
        <p class="submission-text preserve-space">{{ preview.text }}</p>
        <template v-if="preview.missing.length">
          <p>Для подготовки пакета нужно дополнить черновик:</p>
          <ul><li v-for="reason in preview.missing" :key="reason">{{ reason }}</li></ul>
          <button type="button" class="secondary" :disabled="disabled" @click="review">Проверить снова</button>
        </template>
        <form v-else @submit.prevent="finalize">
          <fieldset :disabled="disabled || stale">
            <aside class="message info" role="note">
              Подтверждайте только достоверные сведения о парковке. Правовую оценку даёт Госавтоинспекция.
            </aside>
            <label class="submission-confirm"><input v-model="confirmed" type="checkbox" required /> Я проверил(а) материалы и указываю только то, что наблюдал(а) лично</label>
            <button type="submit" class="primary" :disabled="!confirmed">
              {{ action === 'finalize' ? 'Готовим пакет…' : 'Подтвердить и подготовить пакет' }}
            </button>
          </fieldset>
        </form>
      </template>
    </template>

    <template v-else>
      <p class="muted">Войдите в официальную форму через подтверждённую учётную запись Госуслуг, выберите подразделение по месту события и проверьте данные для ответа. Для подачи нужна почта в российской национальной доменной зоне.</p>
      <p class="muted">Вставьте подготовленный текст, приложите фотографии из распакованного ZIP и отправьте обращение в официальной форме.</p>
      <div class="action-row">
        <button type="button" class="primary" :disabled="disabled" @click="downloadPackage">{{ action === 'download' ? 'Готовим ZIP…' : 'Скачать ZIP' }}</button>
        <a class="secondary button-link" :href="officialPortal" target="_blank" rel="noopener noreferrer">Открыть форму Госавтоинспекции</a>
      </div>
      <button v-if="!preview" type="button" class="secondary" :disabled="disabled || stale" @click="review">
        {{ action === 'preview' ? 'Загружаем…' : 'Показать текст для формы' }}
      </button>
      <div v-else-if="!preview.missing.length" class="submission-outcome">
        <label for="submission-copy-text">Текст обращения
          <textarea id="submission-copy-text" ref="textForCopy" :value="preview.text" rows="9" readonly></textarea>
        </label>
        <button type="button" class="secondary" :disabled="disabled || stale" @click="copyText">Скопировать текст обращения</button>
        <p v-if="copyFeedback" class="small" role="status">{{ copyFeedback }}</p>
      </div>
      <p v-else class="small muted" role="status">Часть материалов пакета недоступна.</p>
      <p v-if="item.status !== 'ready'" class="small muted">Статус указан вами вручную. МВД не передаёт сюда подтверждения или ответы.</p>
      <div v-if="item.status === 'ready' || item.status === 'submitted_by_user'" class="submission-outcome">
        <template v-if="!outcome">
          <button v-if="item.status === 'ready'" type="button" class="secondary" :disabled="disabled || stale" @click="outcome = 'submitted_by_user'">Отметить, что обращение отправлено</button>
          <button v-else type="button" class="secondary" :disabled="disabled || stale" @click="outcome = 'external_response_recorded'">Отметить, что ответ получен</button>
        </template>
        <template v-else>
          <p>{{ outcome === 'submitted_by_user' ? 'Вы уже отправили обращение через официальный сайт?' : 'Вы получили ответ от МВД?' }}</p>
          <div class="action-row">
            <button type="button" class="primary" :disabled="disabled || stale" @click="saveOutcome">{{ action === 'outcome' ? 'Сохраняем…' : 'Сохранить отметку' }}</button>
            <button type="button" class="secondary" :disabled="disabled" @click="outcome = undefined">Отмена</button>
          </div>
        </template>
      </div>
    </template>
  </section>
</template>
