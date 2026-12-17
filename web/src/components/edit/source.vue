<script setup>
import { computed, ref, inject, watch, provide, onMounted } from "vue";
import { useRoute, useRouter } from 'vue-router';
import axios from 'axios';
import sources from './common/sources.vue'
import databasevue from './source/database.vue'
import filevue from './source/file.vue'
import urlvue from './source/url.vue'
import executevue from './source/execute.vue'
import textInput from './source/textInput.vue'
import SourcePreviewModal from './common/SourcePreviewModal.vue';
import GetVariablesConfig from './common/GetVariablesConfig.vue';
import GetVariableRules from './common/GetVariableRules.vue';
import HelpDrawer from './common/HelpDrawer.vue';
import AdminPage from '@/components/admin/ui/AdminPage.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import AdminTip from '@/components/admin/ui/AdminTip.vue';
import EditTitle from './common/EditTitle.vue';
import EditSaveBar from './common/EditSaveBar.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import {
  extractGetVariableNames,
  getRuleVariableNames,
  normalizeGetRules,
  valuesForGetVariables
} from '@/utils/getVariables.js';
import { cleanHeaders, normalizeUrlParameters } from '@/utils/urlSource.js';

const typeSource = "source";
const isPreviewOpen = ref(false);

const route = useRoute();
const router = useRouter();
const goBack = () => router.push({ name: 'edit', query: { tab: 'sources' } });
const showLoopHelp = ref(false);
const showHelp = ref(false);
const apiUrl = inject('apiUrl');
const parameters = inject('parameters', null);

const cloneData = (value) => JSON.parse(JSON.stringify(value ?? null));

const save = inject('save');
save.value.safe()

// const support = ["file", "url", "execute", "database"];
const support = ["file", "url", "database", "text"];
const supportedFlat = ["json", "yml", "csv", "xml", "hcl", "text"];
const supportedDb = ["sqlite", "postgres", "mysql"];

const defaultJsonSource = () => ({
  src: support[0],
  type: supportedFlat[0],
  path: '',
  loop: '',
  query: '',
  parameters: {},
  getDefaults: {}
});

const isFlatSourceType = (src) => src === 'file' || src === 'url' || src === 'execute' || src === 'text';

const normalizeJsonSource = (value) => {
  const normalized = {
    ...defaultJsonSource(),
    ...(value || {})
  };

  if (!support.includes(normalized.src) && normalized.src !== 'execute') {
    normalized.src = support[0];
  }

  if (normalized.src === 'database') {
    if (!supportedDb.includes(normalized.type)) {
      normalized.type = supportedDb[0];
    }
  } else if (isFlatSourceType(normalized.src) && !supportedFlat.includes(normalized.type)) {
    normalized.type = supportedFlat[0];
  }

  if (!normalized.parameters || typeof normalized.parameters !== 'object' || Array.isArray(normalized.parameters)) {
    normalized.parameters = {};
  }

  if (!normalized.getDefaults || typeof normalized.getDefaults !== 'object' || Array.isArray(normalized.getDefaults)) {
    normalized.getDefaults = {};
  }

  // Complété ici, avant la prise de référence : sinon le formulaire URL le
  // ferait après coup et la source paraîtrait modifiée dès l'ouverture.
  if (normalized.src === 'url') {
    normalized.parameters = {
      ...normalized.parameters,
      url: normalizeUrlParameters(normalized.parameters.url)
    };
  }

  return normalized;
};

const SourceInfo = ref(null);
const baselineSourceInfo = ref(null);
const JsonSource = ref(defaultJsonSource());
const baselineJsonSource = ref(defaultJsonSource());
const isLoading = ref(false);
const loadError = ref('');

const isFlatSourceSelected = computed(() => isFlatSourceType(JsonSource.value.src));
const showSourceEditor = computed(
  () => JsonSource.value.src && SourceInfo.value && !isLoading.value && !loadError.value
);
const detectedGetVariables = computed(() => extractGetVariableNames({
  ...JsonSource.value,
  getDefaults: undefined,
  getRules: undefined
}));
// Variables proposées au contrôle : celles de la source, et celles qui ont
// encore une règle sans y figurer.
const ruleGetVariables = computed(() => getRuleVariableNames(
  detectedGetVariables.value,
  JsonSource.value.getRules
));
// Colonne de droite en onglets : sources liées, boucle, variables GET.
const sideTab = ref('sources');
const linkedSourcesCount = ref(0);
const hasLoop = computed(() => String(JsonSource.value.loop || '').trim() !== '');
const sideTabs = computed(() => [
  { id: 'sources', icon: 'bi bi-diagram-3-fill', labelKey: 'edit.sources', count: linkedSourcesCount.value },
  { id: 'loop', icon: 'bi bi-arrow-repeat', labelKey: 'editsource.loop', active: hasLoop.value },
  ...(ruleGetVariables.value.length
    ? [{ id: 'get', icon: 'bi bi-sliders', labelKey: 'editsource.tab_get', count: ruleGetVariables.value.length }]
    : []),
]);
// L'onglet GET disparaît quand la source n'a plus de variable.
watch(sideTabs, (tabs) => {
  if (!tabs.some((tab) => tab.id === sideTab.value)) sideTab.value = 'sources';
});
const sourceGetDefaults = computed(() => valuesForGetVariables(
  detectedGetVariables.value,
  JsonSource.value.getDefaults || {}
));

provide('source', JsonSource);

function updateSource() {
  if (!SourceInfo.value) {
    return Promise.resolve(false);
  }

  if (!JsonSource.value.parameters || typeof JsonSource.value.parameters !== 'object') {
    JsonSource.value.parameters = {};
  }
  JsonSource.value.getDefaults = valuesForGetVariables(
    detectedGetVariables.value,
    JsonSource.value.getDefaults || {}
  );

  // Clear other type parameters
  for (const key in JsonSource.value.parameters) {
    if (key !== JsonSource.value.src) {
      delete JsonSource.value.parameters[key]
    }
  }

  if (JsonSource.value.parameters.url) {
    JsonSource.value.parameters.url.headers = cleanHeaders(JsonSource.value.parameters.url.headers);
  }

  return axios.post(`${apiUrl}/source`, {
    id: SourceInfo.value.id,
    name: SourceInfo.value.name,
    json: JSON.stringify(JsonSource.value)
  })
    .then(function () {
      baselineSourceInfo.value = cloneData(SourceInfo.value);
      baselineJsonSource.value = cloneData(JsonSource.value);
      save.value.status.show()
      return true;
    })
    .catch(function () {
      save.value.status.error()
      return false;
    });
}

// L'aperçu interroge le serveur : il ne connaît que la version enregistrée.
// Avec des modifications en attente, on enregistre donc avant d'ouvrir.
const isSavingForPreview = ref(false);

async function openPreview() {
  if (hasPendingChanges.value) {
    isSavingForPreview.value = true;
    const saved = await updateSource();
    isSavingForPreview.value = false;
    if (!saved) {
      return;
    }
  }
  isPreviewOpen.value = true;
}

// Les formats ne sont pas les mêmes pour une base de données : sans cela le
// formulaire disparaît tant qu'un format n'est pas rechoisi.
function selectSourceType(src) {
  JsonSource.value.src = src;
  const formats = src === 'database' ? supportedDb : supportedFlat;
  if (!formats.includes(JsonSource.value.type)) {
    JsonSource.value.type = formats[0];
  }
}

function updateSourceGetDefaults(value) {
  JsonSource.value.getDefaults = valuesForGetVariables(
    detectedGetVariables.value,
    value || {}
  );
}

// Les règles sont facultatives : sans règle, la clé n'est pas écrite du tout,
// pour ne pas modifier les sources qui n'en ont pas.
function updateSourceGetRules(value) {
  const rules = normalizeGetRules(value);
  if (Object.keys(rules).length) {
    JsonSource.value.getRules = rules;
  } else {
    delete JsonSource.value.getRules;
  }
}

function updateSourceGetStrict(value) {
  if (value) {
    JsonSource.value.getStrict = true;
  } else {
    delete JsonSource.value.getStrict;
  }
}

const fetchSource = async (id) => {
  isLoading.value = true;
  loadError.value = '';

  try {
    const response = await axios.get(`${apiUrl}/source/${id}`);
    const payload = response.data || {};
    SourceInfo.value = cloneData(payload);
    baselineSourceInfo.value = cloneData(payload);

    if (payload.json) {
      try {
        const parsed = JSON.parse(payload.json);
        JsonSource.value = normalizeJsonSource(parsed);
      } catch (error) {
        console.error(`Invalid source payload for source ${id}`, error);
        JsonSource.value = defaultJsonSource();
      }
    } else {
      JsonSource.value = defaultJsonSource();
    }

    baselineJsonSource.value = cloneData(JsonSource.value);
  } catch (error) {
    loadError.value = error.response?.data?.message || `Erreur lors de la récupération des données pour la source ${id}`;
    console.error(`Erreur lors de la récupération des données pour la source ${id}`, error);
  } finally {
    isLoading.value = false;
  }
};

const hasPendingChanges = computed(() => {
  if (!SourceInfo.value || !baselineSourceInfo.value) {
    return false;
  }

  const isJsonSourceChanged = JSON.stringify(baselineJsonSource.value) !== JSON.stringify(JsonSource.value);
  const isSourceInfoChanged = JSON.stringify(baselineSourceInfo.value) !== JSON.stringify(SourceInfo.value);

  return isJsonSourceChanged || isSourceInfoChanged;
});

// Mêmes icônes que la liste des sources de l'accueil d'édition.
const SOURCE_ICONS = {
  file: 'bi bi-file-earmark-text-fill',
  url: 'bi bi-globe2',
  database: 'bi bi-database-fill',
  text: 'bi bi-blockquote-left',
  execute: 'bi bi-terminal-fill',
};
const getSourceIcon = (src) => SOURCE_ICONS[src] || 'bi bi-plug-fill';

watch(hasPendingChanges, (dirty) => {
  if (!save.value.show || !SourceInfo.value) {
    return;
  }

  if (dirty) {
    save.value.status.saveable();
  } else {
    save.value.status.show();
  }
});

onMounted(async () => {
  await fetchSource(route.params.sourceid);
  save.value.function = updateSource
  if (!loadError.value) {
    save.value.status.show()
  }
})

</script>

<template>
  <section class="adm adm-scope is-single is-wide admin-edit-source-page">
    <AdminPage compact :title="SourceInfo?.name || $t('editsource.header')" :subtitle="$t('editsource.subtitle')"
      :icon="getSourceIcon(JsonSource.src)" color="16, 185, 129" :back="$t('menu.edit')" @back="goBack">
      <template v-if="SourceInfo" #title>
        <EditTitle v-model="SourceInfo.name" />
      </template>
      <template v-if="SourceInfo" #side>
        <span class="adm-pill" :style="{ '--adm-c': TONES.off }">ID {{ SourceInfo.id }}</span>
        <span class="adm-pill">
          {{ $t(`edit.source_types.${JsonSource.src}`) }} · {{ String(JsonSource.type || '').toUpperCase() }}
        </span>
        <EditSaveBar part="state" :dirty="hasPendingChanges" />
        <EditSaveBar :dirty="hasPendingChanges" />
      </template>

      <div v-if="isLoading" class="adm-skeleton" role="status" :aria-label="$t('editsource.loading')"></div>

      <div v-else-if="loadError" class="adm-banner is-danger" role="alert">
        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
        <div class="flex-grow-1">
          <strong>{{ $t('editsource.loaderror') }}</strong>
          <div>{{ loadError }}</div>
        </div>
        <button type="button" class="adm-btn" @click="fetchSource(route.params.sourceid)">
          <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ $t('editsource.retry') }}
        </button>
      </div>

      <div v-else class="adm-grid is-editor">
        <AdminCard :title="$t('editsource.config_title')" :hint="$t('editsource.config_help')"
          class="admin-edit-source-main-panel">
          <template #tools>
            <div class="adm-toolbar-end">
              <button type="button" class="adm-btn is-soft" :aria-pressed="showHelp" :title="$t('edit.help.hint')" @click="showHelp = !showHelp">
                <i class="bi bi-life-preserver" aria-hidden="true"></i>{{ $t('edit.help.open') }}
              </button>
              <button type="button" class="adm-btn is-primary" :disabled="isSavingForPreview" @click="openPreview">
                <i class="bi bi-eye-fill" aria-hidden="true"></i>
                {{ hasPendingChanges ? $t('global.save_and_preview') : $t('global.preview') }}
              </button>
            </div>
          </template>
          <div v-if="showSourceEditor" class="adm-stack">
            <div class="adm-field">
              <span class="adm-label">{{ $t('editsource.type_label') }}</span>
              <div class="adm-options">
                <button v-for="item in support" :key="item" type="button" class="adm-option"
                  :class="{ 'is-active': JsonSource.src === item }" :aria-pressed="JsonSource.src === item"
                  @click="selectSourceType(item)">
                  <i :class="getSourceIcon(item)" aria-hidden="true"></i>
                  <span><strong>{{ $t(`edit.source_types.${item}`) }}</strong></span>
                </button>
              </div>
            </div>

            <div v-if="isFlatSourceSelected || JsonSource.src === 'database'" class="adm-field">
              <span class="adm-label">{{ $t('editsource.format') }}</span>
              <div class="adm-filters">
                <button v-for="item in (isFlatSourceSelected ? supportedFlat : supportedDb)" :key="item" type="button"
                  :class="{ 'is-active': JsonSource.type === item }" :aria-pressed="JsonSource.type === item"
                  @click="JsonSource.type = item">
                  {{ item.toUpperCase() }}
                </button>
              </div>
            </div>

            <p v-if="parameters?.enableSecret" class="adm-note">
              <i class="bi bi-shield-lock" aria-hidden="true"></i>
              <span>{{ $t('editsource.secrets_hint') }} <code v-pre>{{ secret.my_secret | secret }}</code></span>
            </p>

            <filevue v-if="JsonSource.src === 'file' && supportedFlat.includes(JsonSource.type)"></filevue>
            <urlvue v-if="JsonSource.src === 'url' && supportedFlat.includes(JsonSource.type)"></urlvue>
            <executevue v-if="JsonSource.src === 'execute' && supportedFlat.includes(JsonSource.type)"></executevue>
            <databasevue v-if="JsonSource.src === 'database' && supportedDb.includes(JsonSource.type)"></databasevue>
            <textInput v-if="JsonSource.src === 'text' && supportedFlat.includes(JsonSource.type)"></textInput>
          </div>
        </AdminCard>

        <section class="adm-card admin-edit-source-side">
          <header class="adm-card-head">
            <div class="adm-filters is-even admin-edit-source-side-tabs" role="tablist"
              :aria-label="$t('editsource.side_tabs')">
              <button v-for="tab in sideTabs" :id="`source-side-tab-${tab.id}`" :key="tab.id" type="button"
                role="tab" :class="{ 'is-active': sideTab === tab.id }" :aria-selected="sideTab === tab.id"
                :aria-controls="`source-side-panel-${tab.id}`" @click="sideTab = tab.id">
                <i :class="tab.icon" aria-hidden="true"></i>{{ $t(tab.labelKey) }}
                <span v-if="tab.count !== undefined" class="adm-count">{{ tab.count }}</span>
                <span v-else-if="tab.active" class="admin-edit-source-side-dot" aria-hidden="true"></span>
              </button>
            </div>
          </header>

          <div v-show="sideTab === 'sources'" id="source-side-panel-sources" class="adm-card-body is-flush"
            role="tabpanel" aria-labelledby="source-side-tab-sources">
            <sources bare :typeSource="typeSource" :parentId="route.params.sourceid"
              @count="linkedSourcesCount = $event" />
          </div>

          <div v-show="sideTab === 'loop'" id="source-side-panel-loop" class="adm-card-body" role="tabpanel"
            aria-labelledby="source-side-tab-loop">
            <div class="adm-stack is-tight">
              <input id="InputLoop" v-model="JsonSource.loop" type="text" class="adm-input adm-mono"
                :aria-label="$t('editsource.loop')" autocomplete="off" spellcheck="false">
              <button type="button" class="adm-link" :aria-expanded="showLoopHelp" @click="showLoopHelp = !showLoopHelp">
                {{ $t('editsource.loopinfo') }}
                <i :class="showLoopHelp ? 'bi bi-chevron-up' : 'bi bi-chevron-down'" aria-hidden="true"></i>
              </button>
              <div v-if="showLoopHelp" class="source-loop-guide">
                <i18n-t keypath="editsource.loop_help_1" tag="p">
                  <template #token><code v-text="'{{ item }}'"></code></template>
                </i18n-t>
                <i18n-t keypath="editsource.loop_help_2" tag="p" class="mb-0">
                  <template #id><code>id</code></template>
                  <template #name><code>nom</code></template>
                  <template #idToken><code v-text="'{{ item.id }}'"></code></template>
                  <template #nameToken><code v-text="'{{ item.nom }}'"></code></template>
                </i18n-t>
              </div>
            </div>
          </div>

          <div v-if="ruleGetVariables.length" v-show="sideTab === 'get'" id="source-side-panel-get"
            class="adm-card-body" role="tabpanel" aria-labelledby="source-side-tab-get">
            <div class="adm-stack">
              <p class="adm-subtitle">
                <i class="bi bi-braces" aria-hidden="true"></i>{{ $t('getVariables.defaults_title') }}
                <AdminTip :text="$t('getVariables.source_help')" />
              </p>
              <GetVariablesConfig bare :model-value="sourceGetDefaults" :variable-names="detectedGetVariables"
                input-id-prefix="source-get-default" @update:model-value="updateSourceGetDefaults" />
              <GetVariableRules :model-value="JsonSource.getRules || {}" :strict="JsonSource.getStrict === true"
                :variable-names="ruleGetVariables" :used-names="detectedGetVariables"
                input-id-prefix="source-get-rule" @update:model-value="updateSourceGetRules"
                @update:strict="updateSourceGetStrict" />
            </div>
          </div>
        </section>
      </div>
    </AdminPage>
  </section>
  <HelpDrawer v-model:open="showHelp" context="source" />
  <SourcePreviewModal
    v-if="SourceInfo"
    :show="isPreviewOpen"
    :sourceId="SourceInfo.id"
    :sourceName="SourceInfo.name"
    :sourceConfig="JsonSource"
    @close="isPreviewOpen = false"
  />
</template>

<style scoped>
/* La colonne de droite reste en haut quand l'éditeur principal est long. */
.admin-edit-source-side {
  align-self: start;
}

/* Largeur selon le libellé : « Variables GET » déborde d'un tiers de colonne. */
.adm-filters.is-even.admin-edit-source-side-tabs {
  width: 100%;
  grid-auto-columns: auto;
}

/* Signale un onglet renseigné qui n'a pas d'effectif à afficher. */
.admin-edit-source-side-dot {
  width: 0.45rem;
  height: 0.45rem;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.7;
}
</style>
