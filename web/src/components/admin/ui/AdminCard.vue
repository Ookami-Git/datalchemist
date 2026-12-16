<script setup>
// Carte de contenu. `flush` retire la marge intérieure, pour un tableau ; le
// slot `foot` reçoit la barre d'actions.
defineProps({
    title: { type: String, default: '' },
    hint: { type: String, default: '' },
    flush: { type: Boolean, default: false },
});
</script>

<template>
    <section class="adm-card">
        <header v-if="title || $slots.tools" class="adm-card-head">
            <div v-if="title">
                <h2 class="adm-card-title">{{ title }}</h2>
                <p v-if="hint" class="adm-card-hint">{{ hint }}</p>
            </div>
            <div v-if="$slots.tools" class="adm-card-tools">
                <slot name="tools" />
            </div>
        </header>
        <div class="adm-card-body" :class="{ 'is-flush': flush }">
            <slot />
        </div>
        <footer v-if="$slots.foot" class="adm-card-foot">
            <slot name="foot" />
        </footer>
    </section>
</template>
