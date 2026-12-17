<script setup>
import { computed, ref, watch } from 'vue';
import { buildCatalog, searchIcons } from './icons.js';

// Champ « icône » : un bouton ouvre la recherche dans toutes les icônes
// Bootstrap Icons et Font Awesome Free ; la classe CSS reste saisissable pour
// une icône venue d'ailleurs.
defineProps({
    id: { type: String, required: true },
});

const value = defineModel({ type: String, default: '' });

// Nombre d'icônes ajoutées à l'affichage à chaque « Afficher plus ».
const PAGE = 240;

const SETS = [
    { id: 'all', labelKey: 'admin.icons.all' },
    { id: 'bi', labelKey: 'admin.icons.bootstrap' },
    { id: 'fa', labelKey: 'admin.icons.fontAwesome' },
];

const open = ref(false);
const catalog = ref(null);
const loadFailed = ref(false);
const query = ref('');
const set = ref('all');
const shown = ref(PAGE);

// Les deux catalogues ne sont téléchargés qu'à la première ouverture.
async function load() {
    if (catalog.value) return;
    loadFailed.value = false;
    try {
        const [bootstrap, fontAwesome] = await Promise.all([
            import('bootstrap-icons/font/bootstrap-icons.json'),
            import('./fa-icons.json'),
        ]);
        catalog.value = buildCatalog(bootstrap.default, fontAwesome.default.icons);
    } catch (error) {
        console.error('Icon catalogue could not be loaded', error);
        loadFailed.value = true;
    }
}

function toggle() {
    open.value = !open.value;
    if (open.value) load();
}

const results = computed(() => (catalog.value ? searchIcons(catalog.value, query.value, set.value) : []));
const visible = computed(() => results.value.slice(0, shown.value));

watch([query, set], () => { shown.value = PAGE; });

function pick(icon) {
    value.value = icon.cls;
}
</script>

<template>
    <div class="adm-iconpicker">
        <div class="adm-input-group">
            <span class="adm-tree-icon"><i :class="value || 'bi bi-image'" aria-hidden="true"></i></span>
            <input :id="id" v-model="value" type="text" class="adm-input adm-mono" placeholder="bi bi-grid"
                autocomplete="off" spellcheck="false">
            <button type="button" class="adm-btn" :class="open ? 'is-soft' : 'is-plain'" :aria-expanded="open"
                @click="toggle">
                <i class="bi bi-search"></i>{{ $t('admin.icons.browse') }}
            </button>
        </div>

        <div v-if="open" class="adm-icons">
            <div class="adm-icons-bar">
                <label class="adm-search">
                    <i class="bi bi-search" aria-hidden="true"></i>
                    <input v-model="query" type="search" :placeholder="$t('admin.icons.search')"
                        :aria-label="$t('admin.icons.search')" autocomplete="off" spellcheck="false">
                </label>
                <div class="adm-filters" role="group">
                    <button v-for="option in SETS" :key="option.id" type="button"
                        :class="{ 'is-active': set === option.id }" @click="set = option.id">
                        {{ $t(option.labelKey) }}
                    </button>
                </div>
            </div>

            <p v-if="loadFailed" class="adm-icons-status">{{ $t('admin.icons.error') }}</p>
            <p v-else-if="!catalog" class="adm-icons-status">{{ $t('admin.icons.loading') }}</p>
            <p v-else-if="!results.length" class="adm-icons-status">{{ $t('admin.icons.none', { query }) }}</p>

            <template v-else>
                <div class="adm-icons-grid">
                    <button v-for="icon in visible" :key="icon.cls" type="button" class="adm-icons-item"
                        :class="{ 'is-active': value === icon.cls }" :title="icon.cls" :aria-label="icon.cls"
                        :aria-pressed="value === icon.cls" @click="pick(icon)">
                        <i :class="icon.cls" aria-hidden="true"></i>
                    </button>
                </div>
                <div class="adm-icons-foot">
                    <span>{{ $t('admin.icons.count', { shown: visible.length, total: results.length }) }}</span>
                    <button v-if="visible.length < results.length" type="button" class="adm-link"
                        @click="shown += PAGE">
                        {{ $t('admin.icons.more') }}
                    </button>
                </div>
            </template>
        </div>
    </div>
</template>
