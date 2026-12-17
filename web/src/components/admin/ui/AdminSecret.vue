<script setup>
// Champ d'un secret que le serveur ne renvoie jamais : seule sa présence est
// connue. Vide, il laisse le secret en place ; « Effacer » demande sa
// suppression à l'enregistrement.
import AdminTip from './AdminTip.vue';

defineProps({
    id: { type: String, required: true },
    label: { type: String, required: true },
    help: { type: String, default: '' },
    // Un secret est déjà enregistré côté serveur.
    isSet: { type: Boolean, default: false },
    disabled: { type: Boolean, default: false },
});

const value = defineModel({ type: String, default: '' });
const clear = defineModel('clear', { type: Boolean, default: false });
</script>

<template>
    <div class="adm-field">
        <div class="adm-label-row">
            <span class="adm-with-tip">
                <label class="adm-label" :for="id">{{ label }}</label>
                <AdminTip v-if="help" :text="help" />
            </span>
            <span class="adm-state" :class="{ 'is-set': isSet && !clear }">
                {{ isSet && !clear ? $t('admin.connectors.git.form.set') : $t('admin.connectors.git.form.notSet') }}
            </span>
        </div>
        <div class="adm-input-group">
            <input :id="id" type="password" class="adm-input" v-model="value" autocomplete="new-password"
                :disabled="disabled || clear" :placeholder="isSet ? $t('admin.connectors.git.form.unchanged') : ''">
            <button v-if="isSet" type="button" class="adm-btn is-plain" :class="{ 'is-active': clear }"
                :aria-pressed="clear" :disabled="disabled" :title="$t('admin.connectors.git.form.clear')"
                :aria-label="$t('admin.connectors.git.form.clear')" @click="clear = !clear">
                <i class="bi bi-eraser"></i>
            </button>
        </div>
        <!-- Une aide riche (liens, code) ne tient pas dans une bulle : elle reste sous le champ. -->
        <p v-if="$slots.help" class="adm-help">
            <slot name="help" />
        </p>
    </div>
</template>
