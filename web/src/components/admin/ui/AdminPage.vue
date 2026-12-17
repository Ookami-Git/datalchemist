<script setup>
// Gabarit d'une page d'administration : un bandeau (icône, titre, chiffres
// clés, action principale) puis le contenu. `color` est la couleur de la
// section, en composantes « R, G, B ».
defineProps({
    title: { type: String, required: true },
    subtitle: { type: String, default: '' },
    // Classe de l'icône du bandeau ; le slot « icon » la remplace (initiales).
    // Le slot « title » remplace le titre (nom modifiable en place) ; le slot
    // « meta » ajoute une rangée de pastilles sous le sous-titre.
    icon: { type: String, default: '' },
    color: { type: String, default: '59, 130, 246' },
    // Libellé du lien de retour ; vide, le lien n'est pas affiché.
    back: { type: String, default: '' },
    // Bandeau réduit à une ligne (écrans d'édition) : retour en icône, pas de
    // sous-titre, actions du slot « meta » à la suite du titre.
    compact: { type: Boolean, default: false },
});

defineEmits(['back']);
</script>

<template>
    <div class="adm-page" :style="{ '--adm-c': color }">
        <header class="adm-hero" :class="{ 'is-compact': compact }">
            <a v-if="compact && back" href="#" class="adm-hero-back" :title="back" :aria-label="back"
                @click.prevent="$emit('back')">
                <i class="bi bi-arrow-left" aria-hidden="true"></i>
            </a>
            <div class="adm-hero-icon">
                <slot name="icon"><i :class="icon" aria-hidden="true"></i></slot>
            </div>
            <div class="adm-hero-text">
                <a v-if="back && !compact" href="#" class="adm-back" @click.prevent="$emit('back')">
                    <i class="bi bi-arrow-left"></i>{{ back }}
                </a>
                <slot name="title"><h1 class="adm-hero-title">{{ title }}</h1></slot>
                <p v-if="subtitle && !compact" class="adm-hero-sub">{{ subtitle }}</p>
                <div v-if="$slots.meta" class="adm-hero-meta">
                    <slot name="meta" />
                </div>
            </div>
            <div v-if="$slots.side" class="adm-hero-side">
                <slot name="side" />
            </div>
        </header>
        <slot />
    </div>
</template>
