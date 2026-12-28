import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'stellaweft-version',
      generateBundle() {
        const version = readFileSync(new URL('../VERSION', import.meta.url), 'utf8').trim()
        this.emitFile({ type: 'asset', fileName: 'version.json', source: JSON.stringify({ version }) })
      },
    },
  ],
  base: './',
  build: { license: { fileName: 'assets/THIRD_PARTY_NOTICES.txt' } },
})
