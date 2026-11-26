<script setup lang="ts">
import type { Credentials } from './types'

defineProps<{ credentials: Credentials; isRegister: boolean; busy: boolean }>()
const emit = defineEmits<{ authenticate: []; navigate: [destination: string] }>()
</script>

<template>
  <section class="auth-layout" aria-labelledby="auth-heading">
    <div class="intro">
      <p class="eyebrow">Внимание к доступной среде</p>
      <h1>Сообщения о парковке</h1>
      <p class="lead">Зафиксируйте возможное нарушение правил парковки и подготовьте сообщение в Госавтоинспекцию.</p>
      <p class="muted">Данные доступны только вам и уполномоченным сотрудникам в рамках их полномочий. Решение о наличии нарушения принимает уполномоченный орган.</p>
    </div>
    <div class="panel auth-panel">
      <h2 id="auth-heading">{{ isRegister ? 'Создать аккаунт' : 'Войти в кабинет' }}</h2>
      <p class="muted">{{ isRegister ? 'Аккаунт нужен для сохранения личных черновиков.' : 'Продолжите работу со своими черновиками.' }}</p>
      <form @submit.prevent="emit('authenticate')">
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
      <p class="auth-switch">{{ isRegister ? 'Уже есть аккаунт?' : 'Первый раз здесь?' }} <a :href="isRegister ? '/login' : '/register'" @click.prevent="emit('navigate', isRegister ? '/login' : '/register')">{{ isRegister ? 'Войти' : 'Создать аккаунт' }}</a></p>
    </div>
  </section>
</template>
