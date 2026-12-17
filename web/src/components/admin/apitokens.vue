<script setup>
import ApiTokens from '@/components/ApiTokens.vue';
import AdminPage from './ui/AdminPage.vue';
import { SECTIONS } from './ui/sections.js';

const section = SECTIONS.apitokens;
</script>

<template>
    <AdminPage :title="$t('apitokens.header')" :subtitle="$t('apitokens.adminSubtitle')" :icon="section.icon"
        :color="section.color">
        <!-- La carte est le composant partagé avec la page « Mon compte ». -->
        <ApiTokens mode="admin" />
    </AdminPage>
</template>
