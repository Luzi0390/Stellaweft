<script setup lang="ts">
import { ref } from 'vue'
import { FileKey, ArrowRight, Terminal, Eye, EyeOff } from '@lucide/vue'
import { t, en, session, requestError } from './state'
import { api } from './api'

const emit = defineEmits<{ signedIn: [] }>()
const token = ref('')
const show = ref(false)
const remember = ref(false)
const busy = ref(false)
const error = ref('')

async function enter() {
  if (!token.value.trim() || busy.value) return
  busy.value = true
  error.value = ''
  const value = token.value.trim()
  token.value = ''
  try {
    await api('session', 'POST', { token: value, remember: remember.value })
    emit('signedIn')
  } catch (e) {
    const status = e instanceof Error ? e.message : ''
    error.value = requestError(e, status === '401'
      ? t('项目令牌无效或已撤销。', 'The project token is invalid or revoked.')
      : status === '403'
        ? t('当前地址不允许令牌登录，请检查服务地址或登录策略。', 'Token sign-in is blocked. Check the address or login policy.')
        : t('登录请求失败，请稍后重试。', 'Sign-in failed. Please try again.'))
  } finally {
    busy.value = false
  }
}
async function chooseFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  token.value = ''
  show.value = false
  try {
    if (file.size > 1024) throw new Error()
    const value = (await file.text()).trim()
    if (!value || /\s/.test(value)) throw new Error()
    error.value = ''
    token.value = value
  } catch {
    error.value = t('无法读取令牌文件，请检查文件内容。', 'Could not read the token file. Check its contents.')
  }
}
</script>
<template>
  <section class="login">
    <form class="signin" @submit.prevent="enter">
      <button type="button" class="icon close" @click="en = !en">{{ en ? '中' : 'EN' }}</button>
      <div class="brand">
        <svg><use href="#brand" /></svg>Stellaweft
      </div>
      <h1>{{ t('进入研究阅览室', 'Open the reading room') }}</h1>
      <p v-if="session?.http_warning" class="warn">
        {{
          t(
            '当前为明文 HTTP，凭证和研究内容可能泄露。建议使用 HTTPS。',
            'Unencrypted HTTP can expose credentials and research. Use HTTPS when possible.'
          )
        }}
      </p>
      <template v-if="session?.token_login">
        <p>
          {{
            t(
              '使用绑定项目的设备令牌登录。请勿使用管理令牌或邀请码。',
              'Use a project device token. Admin tokens and invitations cannot sign in.'
            )
          }}
        </p>
        <label class="inputrow">
          <input
            v-model="token"
            autocomplete="off"
            :type="show ? 'text' : 'password'"
            :placeholder="t('项目令牌', 'Project token')"
            :disabled="busy"
          />
          <button type="button" class="icon" @click="show = !show" :aria-label="t('显示令牌', 'Show token')">
            <EyeOff v-if="show" /><Eye v-else />
          </button>
        </label>
        <div class="file-options">
          <label class="soft"
            ><FileKey />{{ t('选择令牌文件', 'Token file') }}
            <input type="file" @change="chooseFile" :disabled="busy" />
          </label>
          <label v-if="session.remember_enabled && !session.http_warning">
            <input type="checkbox" v-model="remember" />{{ t('记住登录', 'Remember me') }}
          </label>
        </div>
        <p v-if="error" role="alert">
          {{ error }}
        </p>
        <button class="primary" :disabled="busy || !token.trim()">
          {{ busy ? t('登录中…', 'Signing in…') : t('登录', 'Sign in') }}<ArrowRight />
        </button>
      </template>
      <template v-if="session?.cli_login">
        <p class="row">
          <Terminal />{{ t('已绑定项目？可在项目目录运行', 'Already bound? Run in the project folder') }}
        </p>
        <code>stellaweft-client web</code>
      </template>
      <p v-if="!session?.token_login && !session?.cli_login">
        {{ t('当前登录方式不可用，请联系部署者。', 'Sign-in is unavailable. Contact the operator.') }}
      </p>
    </form>
  </section>
</template>
<style scoped>
.login {
  min-height: 100dvh;
  padding: 24px;
  background: url('./night.webp') 75% center/cover;
  display: grid;
  place-items: center;
}
.signin {
  background: var(--paper);
  padding: 36px;
  border-radius: 22px;
  position: relative;
  width: min(100%, 450px);
  box-shadow: 0 20px 80px #10043545;
}
.brand {
  padding: 0;
  margin-bottom: 32px;
}
h1 {
  font-size: 23px;
}
p {
  font-size: 14px;
  line-height: 1.8;
  color: var(--sub);
}
.file-options,
.inputrow {
  display: flex;
  align-items: center;
  gap: 8px;
}
.file-options {
  justify-content: space-between;
  margin: 18px 0;
}

.file-options .soft {
  position: relative;
  overflow: hidden;
}
input[type='file'] {
  position: absolute;
  inset: 0;
  opacity: 0;
  cursor: pointer;
}
.inputrow {
  margin: 12px 0;
  border: 1px solid var(--border);
  padding: 4px 10px;
  border-radius: 8px;
}
.inputrow input {
  border: 0;
  background: transparent;
  flex: 1;
  min-width: 0;
}
.primary {
  width: 100%;
}
</style>
