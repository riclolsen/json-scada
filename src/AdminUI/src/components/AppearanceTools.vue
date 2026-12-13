<template>
    <!-- language -->
    <v-menu :location="login ? 'bottom end' : 'end'" offset="8">
      <template #activator="{ props: menuProps }">
        <v-btn v-bind="menuProps" icon variant="text" size="small" :aria-label="$t('nav.language')">
          <NavIcon name="language" :size="20" />
          <v-tooltip activator="parent" :location="login ? 'bottom' : isRail ? 'end' : 'top'">
            {{ $t('nav.language') }}: {{ currentLocaleName }}
          </v-tooltip>
        </v-btn>
      </template>
      <v-list density="compact" min-width="200" elevation="6" rounded="lg" max-height="70vh">
        <v-list-item
          v-for="l in availableLocales"
          :key="l.value"
          :title="l.title"
          :active="l.value === locale"
          color="primary"
          rounded="lg"
          @click="$emit('update:locale', l.value)"
        ></v-list-item>
      </v-list>
    </v-menu>

    <!-- theme -->
    <v-btn
      icon
      variant="text"
      size="small"
      :aria-label="$t(theme === 'light' ? 'nav.darkTheme' : 'nav.lightTheme')"
      @click="$emit('toggle-theme')"
    >
      <NavIcon :name="theme === 'light' ? 'moon' : 'sun'" :size="20" />
      <v-tooltip activator="parent" :location="login ? 'bottom' : isRail ? 'end' : 'top'">
        {{ $t(theme === 'light' ? 'nav.darkTheme' : 'nav.lightTheme') }}
      </v-tooltip>
    </v-btn>

    <!-- about -->
    <v-btn
      icon
      variant="text"
      size="small"
      :to="aboutItem.route"
      :color="route.path === aboutItem.route ? 'primary' : undefined"
      :aria-label="$t(aboutItem.titleKey)"
      @click="$emit('navigate')"
    >
      <NavIcon :name="aboutItem.id" :size="20" />
      <v-tooltip activator="parent" :location="login ? 'bottom' : isRail ? 'end' : 'top'">{{ $t(aboutItem.titleKey) }}</v-tooltip>
    </v-btn>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import NavIcon from './NavIcon.vue'
import { aboutItem } from '../lib/navItems'

const route = useRoute()
const props = defineProps({
  login: Boolean,
  isRail: Boolean,
  theme: String,
  locale: String,
  availableLocales: Array,
})
defineEmits(['update:locale', 'toggle-theme', 'navigate'])
const currentLocaleName = computed(
  () => props.availableLocales.find((l) => l.value === props.locale)?.title || props.locale
)
</script>
