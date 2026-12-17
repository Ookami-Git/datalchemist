<script setup>
// Titre d'un écran d'édition, modifiable en place : c'est le nom de l'élément.
defineProps({
    modelValue: { type: String, default: '' },
});

defineEmits(['update:modelValue']);
</script>

<template>
    <label class="adm-hero-edit" :title="$t('edit.rename')">
        <i class="bi bi-pencil" aria-hidden="true"></i>
        <input class="adm-hero-input" type="text" :value="modelValue" :placeholder="$t('edit.name')"
            :aria-label="$t('edit.name')" autocomplete="off" spellcheck="false"
            @input="$emit('update:modelValue', $event.target.value)">
    </label>
</template>
