<script setup lang="ts">
import { ref } from 'vue'
import { FileKey, ArrowRight, Terminal, Download, Eye, EyeOff } from '@lucide/vue'
import { t, en, login } from './state'
const token = ref('')
const show = ref(false)
const error = ref(false)
const cli = ref(false)
function chooseExample(id: string) {
  token.value = 'demo-' + id
  error.value = false
}
function enter(value: string) {
  const key = value.trim().toLowerCase()
  token.value = ''
  if (key === 'demo-owner' || key === 'demo-guest') login(key.slice(5))
  else error.value = true
}
async function fileLogin(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file?.name === 'demo.token' && file.size < 20) enter(await file.text())
  else error.value = true
}
</script>
<template>
  <section class="login">
    <form class="signin" @submit.prevent="enter(token)">
      <button type="button" class="icon close" @click="en = !en">{{ en ? '中' : 'EN' }}</button>
      <div class="brand">
        <svg><use href="#brand" /></svg>Stellaweft
      </div>
      <h1>{{ t('进入研究阅览室', 'Open the reading room') }}</h1>
      <p>
        {{
          t(
            '仅供原型体验，请勿输入真实令牌。选择下方演示身份即可填入示例。',
            'Prototype only. Do not enter a real token. Choose an example identity below.'
          )
        }}
      </p>
      <div class="tabs">
        <button
          type="button"
          v-for="id in ['owner', 'guest']"
          :key="id"
          :class="{ active: token === 'demo-' + id }"
          @click="chooseExample(id)"
        >
          {{ id === 'owner' ? 'Owner' : 'Guest' }}
        </button>
      </div>
      <label class="inputrow"
        ><input
          v-model="token"
          autocomplete="off"
          :type="show ? 'text' : 'password'"
          placeholder="demo-owner / demo-guest" /><button
          class="icon"
          type="button"
          @click="show = !show"
          aria-label="Token"
        >
          <EyeOff v-if="show" /><Eye v-else /></button
      ></label>
      <p v-if="error" role="alert">
        {{
          t(
            '仅接受 demo-owner、demo-guest 或下载的 demo.token',
            'Use demo-owner, demo-guest or the sample demo.token'
          )
        }}
      </p>
      <button class="primary">{{ t('登录演示项目', 'Open demo project') }}<ArrowRight /></button>
      <div class="file-options">
        <label class="soft"
          ><FileKey />{{ t('选择示例文件', 'Choose sample')
          }}<input type="file" accept=".token" @change="fileLogin"
        /></label>
        <a href="data:text/plain,demo-owner" download="demo.token"><Download />demo.token</a>
      </div>
      <button type="button" class="option" @click="cli = !cli">
        <Terminal />{{ t('模拟 CLI 登录', 'Simulate CLI sign-in') }}
      </button>
      <div v-if="cli">
        <p>
          {{
            t(
              '模拟已绑定设备执行 stellaweft web 后打开的一次性登录页。',
              'Sample one-time landing page after stellaweft web on a bound device.'
            )
          }}
        </p>
        <button class="soft" type="button" @click="login('owner2')">
          Owner · {{ t('设备 B 进入', 'Open on device B') }}
        </button>
      </div>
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
.file-options a,
.inputrow {
  display: flex;
  align-items: center;
  gap: 8px;
}
.file-options {
  justify-content: space-between;
  margin: 18px 0;
}
.file-options a {
  color: var(--accent);
  font-size: 13px;
}
.file-options label {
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
input {
  border: 0;
  background: transparent;
  flex: 1;
  min-width: 0;
}
.primary {
  width: 100%;
}
</style>
