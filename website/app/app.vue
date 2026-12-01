<script setup lang="ts">
const { siteUrl } = useRuntimeConfig().public
const route = useRoute()

const ogImage = `${siteUrl}/og.png`
const canonical = computed(() => `${siteUrl}${route.path === '/' ? '' : route.path.replace(/\/$/, '')}`)

useSeoMeta({
  robots: 'index, follow, max-image-preview:large, max-snippet:-1, max-video-preview:-1',
  author: 'Ameya Shenoy',
  applicationName: 'dummie',
  ogSiteName: 'dummie',
  ogType: 'website',
  ogLocale: 'en_US',
  ogUrl: () => canonical.value,
  ogImage,
  ogImageWidth: 1200,
  ogImageHeight: 630,
  ogImageType: 'image/png',
  ogImageAlt: 'dummie — a smarter way to work',
  twitterCard: 'summary_large_image',
  twitterImage: ogImage,
  twitterImageAlt: 'dummie — a smarter way to work',
})

useHead({
  link: [{ rel: 'canonical', href: () => canonical.value }],
})
</script>

<template>
  <div>
    <NuxtRouteAnnouncer />
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </div>
</template>
