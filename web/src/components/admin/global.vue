<script setup>
import { computed, inject, onMounted, ref, watch } from 'vue';
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import { SECTIONS } from './ui/sections.js';

const apiUrl = inject('apiUrl');
const save = inject('save');

const section = SECTIONS.global;

const parameter = ref(null);
const originalParameter = ref(null);
const views = ref([]);

const languageOptions = [
    { id: 'en', label: 'English', flagCode: 'gb' },
    { id: 'fr', label: 'Français', flagCode: 'fr' },
];

// Un dégradé d'arrière-plan par thème : les deux paramètres qui le bornent.
const backgroundThemes = [
    { id: 'light', labelKey: 'admin.global.light', icon: 'bi bi-sun-fill', start: 'bg_color_light', end: 'bg_color2_light' },
    { id: 'dark', labelKey: 'admin.global.dark', icon: 'bi bi-moon-stars-fill', start: 'bg_color_dark', end: 'bg_color2_dark' },
];

save.value.safe();

const hasUnsavedChanges = computed(() => {
    if (!parameter.value || !originalParameter.value) {
        return false;
    }

    return Object.keys(parameter.value).some(
        (key) => `${parameter.value[key]}` !== `${originalParameter.value[key]}`
    );
});


function cloneParameters(data) {
    return JSON.parse(JSON.stringify(data));
}

async function saveParameters() {
    if (!parameter.value || !originalParameter.value) {
        return;
    }

    const changedEntries = Object.entries(parameter.value).filter(
        ([key, value]) => `${value}` !== `${originalParameter.value[key]}`
    );

    if (changedEntries.length === 0) {
        save.value.status.show();
        return;
    }

    try {
        await Promise.all(
            changedEntries.map(([key, value]) =>
                axios.put(`${apiUrl}/parameter/${key}`, {
                    Name: key,
                    Value: `${value}`,
                })
            )
        );

        localStorage.setItem('reloadparameters', true);
        originalParameter.value = cloneParameters(parameter.value);
        save.value.status.show();
    } catch (error) {
        console.error('Failed to save global parameters', error);
        save.value.status.error();
    }
}

async function fetchParameters() {
    try {
        const response = await axios.get(`${apiUrl}/parameters/admin`);
        parameter.value = response.data;
        originalParameter.value = cloneParameters(response.data);
    } catch (error) {
        console.error('Failed to fetch admin parameters', error);
    }
}

async function fetchViews() {
    try {
        const response = await axios.get(`${apiUrl}/views`);
        views.value = response.data || [];
    } catch (error) {
        console.error('Failed to fetch views', error);
    }
}

watch(hasUnsavedChanges, (dirty) => {
    if (dirty) {
        save.value.status.saveable();
    } else {
        save.value.status.show();
    }
});

onMounted(async () => {
    save.value.function = saveParameters;
    save.value.status.show();
    await Promise.all([fetchParameters(), fetchViews()]);
});
</script>

<template>
    <AdminPage :title="$t('admin.global.header')" :subtitle="$t('admin.global.subtitle')" :icon="section.icon"
        :color="section.color">
        <template #side>
            <span class="adm-pill" :style="{ '--adm-c': hasUnsavedChanges ? '245, 158, 11' : '16, 185, 129' }">
                <i :class="hasUnsavedChanges ? 'bi bi-exclamation-circle-fill' : 'bi bi-check-circle-fill'"
                    aria-hidden="true"></i>
                {{ hasUnsavedChanges ? $t('admin.global.pending') : $t('admin.global.synced') }}
            </span>
        </template>

        <div v-if="parameter" class="adm-grid">
            <AdminCard :title="$t('admin.global.identity')" :hint="$t('admin.global.identityHint')">
                <div class="adm-form">
                    <div class="adm-field">
                        <label class="adm-label" for="GlobalName">{{ $t('admin.global.name') }}</label>
                        <input id="GlobalName" type="text" class="adm-input" v-model="parameter.name">
                        <p class="adm-help">{{ $t('admin.global.nameHelp') }}</p>
                    </div>

                    <div class="adm-field">
                        <label class="adm-label" for="GlobalDefaultView">{{ $t('admin.global.defaultview') }}</label>
                        <select id="GlobalDefaultView" class="adm-input" v-model="parameter.defaultview">
                            <option value="">—</option>
                            <option v-for="view in views" :key="view.id" :value="view.id">{{ view.name }}</option>
                        </select>
                        <p class="adm-help">{{ $t('admin.global.defaultviewHelp') }}</p>
                    </div>

                    <div class="adm-field">
                        <span class="adm-label">{{ $t('admin.global.lang') }}</span>
                        <div class="adm-options" role="group" :aria-label="$t('admin.global.lang')">
                            <button v-for="language in languageOptions" :key="language.id" type="button"
                                class="adm-option" :class="{ 'is-active': parameter.lang === language.id }"
                                :aria-pressed="parameter.lang === language.id" @click="parameter.lang = language.id">
                                <span class="fi" :class="`fi-${language.flagCode}`" aria-hidden="true"></span>
                                <strong>{{ language.label }}</strong>
                            </button>
                        </div>
                        <p class="adm-help">{{ $t('admin.global.langHelp') }}</p>
                    </div>
                </div>
            </AdminCard>

            <AdminCard :title="$t('admin.global.bg')" :hint="$t('admin.global.bgHelp')">
                <div class="adm-form-row">
                    <div v-for="theme in backgroundThemes" :key="theme.id" class="adm-gradient">
                        <div class="adm-gradient-preview"
                            :style="{ background: `linear-gradient(to right, ${parameter[theme.start]}, ${parameter[theme.end]})` }">
                            <span class="adm-gradient-name">
                                <i :class="theme.icon" aria-hidden="true"></i>{{ $t(theme.labelKey) }}
                            </span>
                        </div>
                        <div class="adm-swatches">
                            <label class="adm-swatch">
                                <input type="color" v-model="parameter[theme.start]">
                                <span>
                                    <strong>{{ $t('admin.global.colorStart') }}</strong>
                                    <code>{{ parameter[theme.start] }}</code>
                                </span>
                            </label>
                            <label class="adm-swatch">
                                <input type="color" v-model="parameter[theme.end]">
                                <span>
                                    <strong>{{ $t('admin.global.colorEnd') }}</strong>
                                    <code>{{ parameter[theme.end] }}</code>
                                </span>
                            </label>
                        </div>
                    </div>
                </div>
            </AdminCard>
        </div>

        <div v-else class="adm-skeleton" aria-hidden="true"></div>
    </AdminPage>
</template>
