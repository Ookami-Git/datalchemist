<script setup>
// État d'enregistrement d'un écran d'édition, et bouton d'enregistrement tant
// qu'il reste des modifications. Le bouton de la barre latérale reste actif :
// les deux appellent la même fonction, fournie par App.vue (`save`).
import { inject, onBeforeUnmount, onMounted } from 'vue';
import { TONES } from '@/components/admin/ui/tones.js';

const props = defineProps({
    dirty: { type: Boolean, default: false },
    // 'state' : la pastille d'état ; 'action' : le bouton d'enregistrement.
    part: { type: String, default: 'action' },
});

const save = inject('save');

// Ctrl+S (Cmd+S sur Mac) enregistre, au lieu d'ouvrir « Enregistrer la page ».
function onKeydown(event) {
    if (!(event.ctrlKey || event.metaKey) || event.altKey || event.key.toLowerCase() !== 's') return;
    event.preventDefault();
    if (props.dirty) save.value.function();
}

onMounted(() => {
    if (props.part === 'action') window.addEventListener('keydown', onKeydown);
});

onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown));
</script>

<template>
    <span v-if="part === 'state'" class="adm-pill" :style="{ '--adm-c': dirty ? TONES.warn : TONES.ok }">
        <i :class="dirty ? 'bi bi-circle-fill' : 'bi bi-check2'" aria-hidden="true"></i>
        {{ dirty ? $t('edit.state.modified') : $t('edit.state.saved') }}
    </span>
    <button v-else-if="dirty" type="button" class="adm-btn is-primary" :style="{ '--adm-c': TONES.ok }" :title="$t('edit.save_shortcut')" @click="save.function()">
        <i class="bi bi-save" aria-hidden="true"></i>{{ $t('save.label') }}
    </button>
</template>
