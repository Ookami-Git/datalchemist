<script setup>
// Gabarit d'une page d'administration : un bandeau (icône, titre, chiffres
// clés, action principale) puis le contenu. `color` est la couleur de la
// section, en composantes « R, G, B ».
defineProps({
    title: { type: String, required: true },
    subtitle: { type: String, default: '' },
    // Classe de l'icône du bandeau ; le slot « icon » la remplace (initiales).
    icon: { type: String, default: '' },
    color: { type: String, default: '59, 130, 246' },
    // Libellé du lien de retour ; vide, le lien n'est pas affiché.
    back: { type: String, default: '' },
});

defineEmits(['back']);
</script>

<template>
    <div class="adm-page" :style="{ '--adm-c': color }">
        <header class="adm-hero">
            <div class="adm-hero-icon">
                <slot name="icon"><i :class="icon" aria-hidden="true"></i></slot>
            </div>
            <div class="adm-hero-text">
                <a v-if="back" href="#" class="adm-back" @click.prevent="$emit('back')">
                    <i class="bi bi-arrow-left"></i>{{ back }}
                </a>
                <h1 class="adm-hero-title">{{ title }}</h1>
                <p v-if="subtitle" class="adm-hero-sub">{{ subtitle }}</p>
            </div>
            <div v-if="$slots.side" class="adm-hero-side">
                <slot name="side" />
            </div>
        </header>
        <slot />
    </div>
</template>
