<script setup>
// Fenêtre de dialogue pilotée par un v-if du parent (sans le JS de Bootstrap).
// Un clic hors de la fenêtre ou la touche Échap émet `close`.
import { onBeforeUnmount, onMounted } from 'vue';

defineProps({
    title: { type: String, required: true },
    subtitle: { type: String, default: '' },
    icon: { type: String, default: '' },
    // Couleur « R, G, B » ; par défaut celle de la section.
    color: { type: String, default: '' },
    danger: { type: Boolean, default: false },
    // '' | 'lg' | 'xl'
    size: { type: String, default: '' },
});

const emit = defineEmits(['close']);

function onKeydown(event) {
    if (event.key === 'Escape') {
        emit('close');
    }
}

onMounted(() => document.addEventListener('keydown', onKeydown));
onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown));
</script>

<template>
    <div class="modal adm-modal adm-dialog" :class="{ 'is-danger': danger }" tabindex="-1" role="dialog"
        aria-modal="true" :style="color ? { '--adm-c': color } : null" @click.self="emit('close')">
        <div class="modal-dialog modal-dialog-centered modal-dialog-scrollable" :class="size ? `modal-${size}` : ''"
            role="document">
            <div class="modal-content">
                <div class="modal-header">
                    <span v-if="icon" class="adm-modal-icon"><i :class="icon" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title">{{ title }}</h2>
                        <p v-if="subtitle" class="adm-modal-sub">{{ subtitle }}</p>
                    </div>
                    <button type="button" class="btn-close" :aria-label="$t('global.close')"
                        @click="emit('close')"></button>
                </div>
                <div class="modal-body">
                    <slot />
                </div>
                <div v-if="$slots.footer" class="modal-footer">
                    <slot name="footer" />
                </div>
            </div>
        </div>
    </div>
</template>
