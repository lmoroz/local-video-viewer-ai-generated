<script setup>
  import { onBeforeMount, onBeforeUnmount, onMounted } from 'vue'
  import { fadeIn, fadeOut } from '@/shared/lib/animations.js'
  import useMuddleClickHandler from '@/shared/lib/useMuddleClickHandler.js'
  import useExternalLinks from '@/shared/lib/useExternalLinks.js'

  onBeforeMount(() => {
    document.addEventListener('auxclick', useMuddleClickHandler)
    document.addEventListener('click', useExternalLinks)
    document.addEventListener('auxclick', useExternalLinks)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('auxclick', useMuddleClickHandler)
    document.removeEventListener('click', useExternalLinks)
    document.removeEventListener('auxclick', useExternalLinks)
  })

  onMounted(() => document.body.classList.add('is-desktop'))
</script>

<template>
  <WindowTitleBar />
  <div class="wrapper">
    <router-view v-slot="{ Component }">
      <transition
        @enter="fadeIn"
        @leave="fadeOut"
        v-bind:css="false"
        mode="out-in">
        <keep-alive include="HomePage">
          <component :is="Component" />
        </keep-alive>
      </transition>
    </router-view>
  </div>
</template>
