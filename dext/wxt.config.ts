import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'wxt'

export default defineConfig({
  modules: ['@wxt-dev/module-vue'],
  manifest: ({ browser }) => ({
    name: 'dummie',
    description: 'Chat with the agent on your dummie VM, with your browser as its context',
    // The dummie URL is only known at runtime, and the agent's tools read whatever page is open.
    host_permissions: ['<all_urls>'],
    permissions: ['storage', 'tabs', 'scripting', ...(browser === 'firefox' ? [] : ['sidePanel'])],
    action: { default_title: 'Open dummie' },
    ...(browser === 'firefox' && {
      browser_specific_settings: { gecko: { id: 'dext@dummie', strict_min_version: '128.0' } },
    }),
  }),
  vite: () => ({
    plugins: [tailwindcss()],
  }),
  webExt: {
    chromiumArgs: ['--test-type'],
    // Firefox's sidebar side is the user's choice; dev opens it on the right like Chrome's.
    firefoxPref: { 'sidebar.position_start': false },
    binaries: process.env.FIREFOX_PATH ? { firefox: process.env.FIREFOX_PATH } : undefined,
  },
})
