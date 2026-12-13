<template>
  <div class="login">
    <GridLandscape />
    <form class="signin" @submit.prevent="login">
      <h1>{{ t('workspace.signIn') }}</h1>
      <label for="username">{{ t('login.username') }}</label>
      <div class="credential">
        <NavIcon name="user" :size="20" />
        <input id="username" v-model="username" name="username" autocomplete="username"
          autocapitalize="none" :spellcheck="false" required autofocus :readonly="busy" />
      </div>
      <label for="password">{{ t('login.password') }}</label>
      <div class="credential">
        <NavIcon name="password" :size="20" />
        <input id="password" v-model="password" name="password" autocomplete="current-password"
          :type="reveal ? 'text' : 'password'" required :readonly="busy" />
        <button type="button" :aria-label="t(reveal ? 'workspace.hidePassword' : 'workspace.showPassword')"
          @click="reveal = !reveal">
          <NavIcon :name="reveal ? 'eyeOff' : 'eye'" :size="20" />
        </button>
      </div>
      <p v-if="error" role="alert">{{ t(error) }}</p>
      <v-btn block type="submit" class="submit" color="primary" height="48" variant="flat" :loading="busy">
        {{ t('workspace.signIn') }} <NavIcon name="arrow" :size="19" class="ms-2" />
      </v-btn>
    </form>
  </div>
</template>

<script setup>
import { ref, inject } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import GridLandscape from './GridLandscape.vue'
import NavIcon from './NavIcon.vue'

const router = useRouter()
const { t } = useI18n()
const setLoggedInUser = inject('setLoggedInUser')
const username = ref('')
const password = ref('')
const reveal = ref(false)
const busy = ref(false)
const error = ref('')

async function login() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const response = await fetch('/Invoke/auth/signin', {
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      method: 'POST',
      body: JSON.stringify({ username: username.value, password: password.value }),
    })
    const data = await response.json()
    if (!response.ok || !data.ok) {
      error.value = response.status >= 500 ? 'tabularViewer.serverFail' : 'login.errorMessage'
      return
    }
    setLoggedInUser(username.value)
    password.value = ''
    await router.replace('/dashboard')
  } catch {
    error.value = 'tabularViewer.serverFail'
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.login {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  padding: 104px clamp(40px, 9vw, 200px) 80px;
  background: #0a192a;
}
.signin {
  position: relative;
  width: min(100%, 414px);
  padding: clamp(26px, 3vw, 40px);
  border: 1px solid var(--ui-line);
  border-radius: 22px;
  background: rgba(var(--v-theme-surface), .96);
  box-shadow: 0 24px 72px #03102152;
}
h1 {
  font-size: 1.85rem;
  font-weight: 650;
  letter-spacing: -.035em;
  line-height: 1.25;
  margin: 0 0 28px;
}
label {
  display: block;
  font-size: .875rem;
  font-weight: 550;
  margin: 20px 0 8px;
}
.credential {
  display: flex;
  align-items: center;
  gap: 12px;
  padding-inline-start: 14px;
  color: var(--ui-muted);
  background: rgb(var(--v-theme-background));
  border: 1px solid rgba(var(--v-theme-on-surface), .23);
  border-radius: 9px;
}
.credential:focus-within {
  border-color: rgb(var(--v-theme-primary));
  box-shadow: 0 0 0 3px rgba(var(--v-theme-primary), .12);
  color: rgb(var(--v-theme-primary));
}
input, .credential button {
  border: 0;
  background: transparent;
  font: inherit;
}
.credential button { cursor: pointer; }
input {
  color: rgb(var(--v-theme-on-surface));
  height: 46px;
  min-width: 0;
  flex: 1;
  outline: none;
}
.credential button {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  color: var(--ui-muted);
}
p {
  margin-top: 16px;
  color: rgb(var(--v-theme-error));
  font-size: .875rem;
}
.submit {
  margin-top: 28px;
  font-size: .96rem;
}
@media (max-width: 820px) {
  .login { justify-content: center; padding: 104px 20px 40px; }
  .landscape { opacity: .8; }
}
</style>
