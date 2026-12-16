import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'wxt'

export default defineConfig({
  modules: ['@wxt-dev/module-vue'],
  manifest: ({ browser }) => ({
    name: 'dummie',
    homepage_url: 'https://www.dummie.dev',
    description: 'Chat with the agent on your dummie VM, with your browser as its context',
    // The dummie URL is only known at runtime, and the agent's tools read whatever page is open.
    host_permissions: ['<all_urls>'],
    permissions: ['storage', 'tabs', 'scripting', ...(browser === 'firefox' ? ['contextualIdentities', 'cookies'] : ['sidePanel'])],
    action: { default_title: 'Open dummie' },
    ...(browser === 'firefox' && {
      browser_specific_settings: {
        gecko: {
          id: 'dext@dummie.dev',
          strict_min_version: '140.0',
          // Tab urls, page text and screenshots go to the user's own dummie server.
          data_collection_permissions: { required: ['browsingActivity', 'websiteContent'] },
        },
        gecko_android: { strict_min_version: '142.0' },
      },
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
