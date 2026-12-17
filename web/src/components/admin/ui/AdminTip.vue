<script setup>
// Aide repliée derrière un (?). La bulle s'ouvre au survol, au focus ou au
// toucher, et se ferme quand le pointeur ou le focus s'en va. Le clic ouvre
// sans basculer : au survol, il refermerait la bulle qu'on veut lire. Elle est
// rendue dans <body> pour ne pas être rognée par une carte, et recalée pour
// rester dans la fenêtre.
import { nextTick, onBeforeUnmount, ref } from 'vue';

defineProps({
  text: { type: String, required: true },
});

const MARGIN = 8;
const isOpen = ref(false);
const button = ref(null);
const bubble = ref(null);
const position = ref({});

function place() {
  if (!button.value || !bubble.value) return;
  const anchor = button.value.getBoundingClientRect();
  const width = bubble.value.offsetWidth;
  const left = Math.min(
    Math.max(anchor.left + anchor.width / 2 - width / 2, MARGIN),
    window.innerWidth - width - MARGIN
  );
  position.value = { top: `${anchor.bottom + 6}px`, left: `${left}px` };
}

async function show() {
  if (isOpen.value) return;
  isOpen.value = true;
  // La bulle est en position fixe : elle se referme plutôt que de dériver.
  window.addEventListener('scroll', hide, true);
  window.addEventListener('resize', hide);
  await nextTick();
  place();
}

function hide() {
  isOpen.value = false;
  window.removeEventListener('scroll', hide, true);
  window.removeEventListener('resize', hide);
}

onBeforeUnmount(hide);
</script>

<template>
  <button ref="button" type="button" class="adm-tip" :aria-label="text" :aria-expanded="isOpen"
    @mouseenter="show" @mouseleave="hide" @focus="show" @blur="hide" @click.prevent.stop="show"
    @keydown.esc="hide">
    <i class="bi bi-question-circle" aria-hidden="true"></i>
  </button>
  <Teleport to="body">
    <div v-if="isOpen" ref="bubble" class="adm-tip-bubble" :style="position" aria-hidden="true">{{ text }}</div>
  </Teleport>
</template>

<style scoped>
.adm-tip {
  display: inline-flex;
  flex: none;
  align-items: center;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font-size: 0.85rem;
  line-height: 1;
  opacity: 0.6;
  cursor: help;
}

.adm-tip:hover,
.adm-tip:focus-visible,
.adm-tip[aria-expanded='true'] {
  opacity: 1;
}

.adm-tip:focus-visible {
  border-radius: 50%;
  outline: 2px solid currentColor;
  outline-offset: 1px;
}

/* Rendue hors de .adm : les couleurs viennent de Bootstrap, qui suit le thème
   clair ou sombre posé sur <html>. */
.adm-tip-bubble {
  position: fixed;
  z-index: 2000;
  max-width: min(18rem, calc(100vw - 16px));
  padding: 0.45rem 0.65rem;
  border: 1px solid var(--bs-border-color);
  border-radius: 0.5rem;
  background: var(--bs-tertiary-bg);
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.25);
  color: var(--bs-body-color);
  font-size: 0.8rem;
  font-weight: 400;
  letter-spacing: normal;
  line-height: 1.4;
  text-transform: none;
  pointer-events: none;
}
</style>
