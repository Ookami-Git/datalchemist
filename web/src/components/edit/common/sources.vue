<script setup>
import { computed, ref, inject, onMounted, watch } from "vue";
import axios from 'axios';
import { useI18n } from 'vue-i18n';
import SourcePreviewModal from './SourcePreviewModal.vue';
import GetVariablesConfig from './GetVariablesConfig.vue';
import { extractGetVariableNames, valuesForGetVariables } from '@/utils/getVariables.js';

const props = defineProps({
  typeSource: String,
  parentId: [String, Number],
  // L'écran sait insérer un jeton au curseur de son éditeur.
  canInsert: { type: Boolean, default: false },
  // Sans carte ni en-tête, pour s'insérer dans un onglet de l'écran parent.
  bare: { type: Boolean, default: false },
});

const emit = defineEmits(['source-change', 'insert', 'count']);

// Mêmes icônes que la liste des sources de l'accueil d'édition.
const SOURCE_ICONS = {
  file: 'bi bi-file-earmark-text-fill',
  url: 'bi bi-globe2',
  database: 'bi bi-database-fill',
  text: 'bi bi-blockquote-left',
  execute: 'bi bi-terminal-fill',
};
const sourceIcon = (id) => SOURCE_ICONS[getSourceDetail(id)?.config?.src] || 'bi bi-plug-fill';

// Sources dont les variables GET sont dépliées.
const openGetIds = ref([]);
const isGetOpen = (id) => openGetIds.value.includes(id);
const toggleGet = (id) => {
  openGetIds.value = isGetOpen(id) ? openGetIds.value.filter((entry) => entry !== id) : [...openGetIds.value, id];
};

const tokensOf = (item) => [
  { key: `sid-${item.id}`, text: getSourceIdToken(item) },
  { key: `sn-${item.id}`, text: getSourceNameToken(item) },
];

const apiUrl = inject('apiUrl');
const { t } = useI18n();

const previewSourceId = ref(null)
const previewSourceName = ref('')
const isPreviewOpen = ref(false)

const openSourcePreview = (id, name) => {
  previewSourceId.value = id
  previewSourceName.value = name
  isPreviewOpen.value = true
}

const openBrace = '{{'
const closeBrace = '}}'

const selectedSource = ref('');
const activeSources = ref([]);
const availableSources = ref([]);
const copiedTokenKey = ref(null);
const sourceDetails = ref({});

const hasAvailableSources = computed(() => availableSources.value.length > 0);
const hasActiveSources = computed(() => activeSources.value.length > 0);
// Le parent affiche l'effectif sur son onglet quand le titre est masqué.
watch(() => activeSources.value.length, (count) => emit('count', count), { immediate: true });
const previewSourceConfig = computed(() => getSourceDetail(previewSourceId.value)?.config || null);

const sortById = (list) => list.sort((a, b) => a.id - b.id);
const SIMPLE_SN_KEY_PATTERN = /^[A-Za-z_$][A-Za-z0-9_$]*$/;

const getSourceIdToken = (item) => `${openBrace} sid.s${item.id} ${closeBrace}`;

const getSourceNameToken = (item) => {
  const sourceName = String(item?.name ?? '');
  if (SIMPLE_SN_KEY_PATTERN.test(sourceName)) {
    return `${openBrace} sn.${sourceName} ${closeBrace}`;
  }
  return `${openBrace} sn[${JSON.stringify(sourceName)}] ${closeBrace}`;
};

const getSourceDetail = (sourceId) => sourceDetails.value[sourceId] || null;

const getSourceGetVariables = (sourceId) => getSourceDetail(sourceId)?.getVariables || [];

const getSourceGetDefaults = (sourceId) => valuesForGetVariables(
  getSourceGetVariables(sourceId),
  getSourceDetail(sourceId)?.config?.getDefaults || {}
);

function setSourceDetail(sourceId, detail) {
  sourceDetails.value = {
    ...sourceDetails.value,
    [sourceId]: detail
  };
}

async function loadSourceDetail(source) {
  if (!source?.id) return;

  try {
    const response = await axios.get(`${apiUrl}/source/${source.id}`);
    const payload = response.data || {};
    const config = payload.json ? JSON.parse(payload.json) : {};
    const getVariables = extractGetVariableNames({
      ...config,
      getDefaults: undefined,
      getRules: undefined
    });

    setSourceDetail(source.id, {
      payload,
      config,
      getVariables,
      saving: false,
      error: '',
      saved: false
    });
  } catch (error) {
    setSourceDetail(source.id, {
      payload: source,
      config: {},
      getVariables: [],
      saving: false,
      error: t('edit.linked_sources.get_load_error'),
      saved: false
    });
    console.error('Unable to load source detail', error);
  }
}

async function loadActiveSourceDetails() {
  await Promise.all(activeSources.value.map((source) => loadSourceDetail(source)));
}

function updateSourceGetDefaults(source, value) {
  const detail = getSourceDetail(source.id);
  if (!detail) return;

  setSourceDetail(source.id, {
    ...detail,
    config: {
      ...detail.config,
      getDefaults: valuesForGetVariables(detail.getVariables, value || {})
    },
    saved: false,
    error: ''
  });
}

async function saveSourceGetDefaults(source) {
  const detail = getSourceDetail(source.id);
  if (!detail) return;

  setSourceDetail(source.id, { ...detail, saving: true, error: '', saved: false });

  try {
    const payload = detail.payload || source;
    const config = {
      ...detail.config,
      getDefaults: valuesForGetVariables(detail.getVariables, detail.config?.getDefaults || {})
    };

    await axios.post(`${apiUrl}/source`, {
      id: payload.id || source.id,
      name: payload.name || source.name,
      json: JSON.stringify(config)
    });

    setSourceDetail(source.id, {
      ...detail,
      config,
      saving: false,
      error: '',
      saved: true
    });
    emit('source-change');
  } catch (error) {
    setSourceDetail(source.id, {
      ...detail,
      saving: false,
      error: t('edit.linked_sources.get_save_error'),
      saved: false
    });
    console.error('Unable to save source GET defaults', error);
  }
}

const copySourceToken = async (tokenKey, textToCopy) => {
  if (!textToCopy) {
    return;
  }

  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(textToCopy);
    } else {
      const textArea = document.createElement('textarea');
      textArea.value = textToCopy;
      textArea.setAttribute('readonly', '');
      textArea.style.position = 'fixed';
      textArea.style.left = '-9999px';
      document.body.appendChild(textArea);
      textArea.select();
      document.execCommand('copy');
      document.body.removeChild(textArea);
    }

    copiedTokenKey.value = tokenKey;
    window.setTimeout(() => {
      if (copiedTokenKey.value === tokenKey) {
        copiedTokenKey.value = null;
      }
    }, 1500);
  } catch (error) {
    console.error('Unable to copy source placeholders', error);
  }
};

const addItem = async () => {
  if (!selectedSource.value || !selectedSource.value.id) {
    return;
  }

  try {
    await linkSource(selectedSource.value.id);
  } catch (error) {
    console.log(error);
    return;
  }

  activeSources.value.push(selectedSource.value);
  sortById(activeSources.value);
  await loadSourceDetail(selectedSource.value);

  const index = availableSources.value.indexOf(selectedSource.value);
  if (index > -1) {
    availableSources.value.splice(index, 1);
  }
  selectedSource.value = '';
  emit('source-change');
};

const removeItem = async (index) => {
  if (index < 0 || index >= activeSources.value.length) {
    return;
  }

  const source = activeSources.value[index];

  try {
    await unlinkSource(source.id);
  } catch (error) {
    console.log(error);
    return;
  }

  availableSources.value.push(source);
  sortById(availableSources.value);
  activeSources.value.splice(index, 1);
  const nextDetails = { ...sourceDetails.value };
  delete nextDetails[source.id];
  sourceDetails.value = nextDetails;
  emit('source-change');
};

const fetchSources = async () => {
  try {
    const [allSourcesResponse, activeSourcesResponse] = await Promise.all([
      axios.get(`${apiUrl}/sources`),
      axios.get(`${apiUrl}/${props.typeSource}/sources/${props.parentId}`)
    ]);

    if (allSourcesResponse.data) {
      availableSources.value = allSourcesResponse.data;
      if (props.typeSource === 'source') {
        // Exclude source linked to itself.
        availableSources.value = availableSources.value.filter(item => item.id !== Number(props.parentId));
      }
    }

    if (activeSourcesResponse.data) {
      activeSources.value = activeSourcesResponse.data;
    }
    diffArray();
    sortById(availableSources.value);
    sortById(activeSources.value);
    await loadActiveSourceDetails();
    selectedSource.value = '';
  } catch (error) {
    console.error(`Erreur lors de la récupération des objets`, error);
  }
};

function diffArray() {
  if (activeSources.value) {
    const result = availableSources.value.filter(aItem => {
      return !activeSources.value.some(bItem => JSON.stringify(aItem) === JSON.stringify(bItem));
    });
    availableSources.value = result;
  }
}

/**
 * Sends a POST request to the server to require an source for this item.
 *
 * @param {string} id - The ID of the source to require.
 * @return {Promise} A Promise that resolves with the server response or rejects with an error.
 */
function linkSource(id) {
  const data = props.typeSource === 'item' ? {
    item_id: parseInt(props.parentId),
    source_id: parseInt(id),
  } : {
    source_id: parseInt(props.parentId),
    required_source_id: parseInt(id),
  };

  return axios.post(`${apiUrl}/${props.typeSource}/require`, data);
}

/**
 * Unlinks an source from this item on the server.
 *
 * @param {string} id - The ID of the source to unlink.
 * @return {Promise} A Promise that resolves with the server response or rejects with an error.
 */
function unlinkSource(id) {
  return axios.delete(`${apiUrl}/${props.typeSource}/${props.parentId}/require/${id}`);
}

onMounted(async () => {
  await fetchSources();
});
</script>

<template>
  <component :is="bare ? 'div' : 'section'" :class="{ 'adm-card edit-item-sources-card': !bare }">
    <header v-if="!bare" class="adm-card-head">
      <div>
        <h2 class="adm-card-title">
          {{ $t('edit.sources') }}
          <span class="adm-count">{{ activeSources.length }}</span>
        </h2>
      </div>
      <div v-if="props.typeSource === 'item'" class="adm-card-tools adm-toolbar-end">
        <a class="adm-btn" :href="`${apiUrl}/data/${props.typeSource}/${props.parentId}`" target="_blank"
          :title="$t('edit.linked_sources.raw_data_hint')">
          <i class="bi bi-braces" aria-hidden="true"></i>{{ $t('edit.linked_sources.raw_data') }}
        </a>
      </div>
    </header>

    <div :class="{ 'adm-card-body is-flush': !bare }">
      <p v-if="!hasActiveSources" class="lsrc-empty">{{ $t('edit.linked_sources.none') }}</p>

      <ul v-else class="lsrc-list">
        <li v-for="(item, index) in activeSources" :key="item.id" class="lsrc">
          <div class="lsrc-head">
            <span class="lsrc-icon"><i :class="sourceIcon(item.id)" aria-hidden="true"></i></span>
            <button type="button" class="lsrc-name" :title="$t('edit.linked_sources.preview')"
              @click="openSourcePreview(item.id, item.name)">
              <span>{{ item.name }}</span>
              <small>#{{ item.id }}</small>
            </button>
            <div class="lsrc-actions">
              <button type="button" class="adm-action" :title="$t('edit.linked_sources.preview')"
                :aria-label="$t('edit.linked_sources.preview')" @click="openSourcePreview(item.id, item.name)">
                <i class="bi bi-eye" aria-hidden="true"></i>
              </button>
              <RouterLink class="adm-action" :to="{ name: 'editsource', params: { sourceid: item.id } }" target="_blank"
                :title="$t('edit.linked_sources.open')" :aria-label="$t('edit.linked_sources.open')">
                <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>
              </RouterLink>
              <button type="button" class="adm-action is-danger" :title="$t('edit.linked_sources.unlink')"
                :aria-label="$t('edit.linked_sources.unlink')" @click="removeItem(index)">
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </div>
          </div>

          <div class="lsrc-tokens">
            <div v-for="token in tokensOf(item)" :key="token.key" class="lsrc-token">
              <button type="button" class="lsrc-token-code" :title="`${$t('global.copy')} : ${token.text}`"
                @click="copySourceToken(token.key, token.text)">
                <code>{{ token.text }}</code>
                <i :class="copiedTokenKey === token.key ? 'bi bi-check2' : 'bi bi-clipboard'" aria-hidden="true"></i>
              </button>
              <button v-if="canInsert" type="button" class="lsrc-token-insert" :title="$t('edit.help.insert')"
                :aria-label="`${$t('edit.help.insert')} ${token.text}`" @click="emit('insert', { text: token.text, kind: null })">
                <i class="bi bi-box-arrow-in-left" aria-hidden="true"></i>
              </button>
            </div>
          </div>

          <template v-if="props.typeSource === 'item' && getSourceGetVariables(item.id).length">
            <button type="button" class="lsrc-get-toggle" :aria-expanded="isGetOpen(item.id)" @click="toggleGet(item.id)">
              <i class="bi bi-sliders" aria-hidden="true"></i>
              {{ $t('getVariables.source_title') }}
              <span class="adm-count">{{ getSourceGetVariables(item.id).length }}</span>
              <i :class="isGetOpen(item.id) ? 'bi bi-chevron-up' : 'bi bi-chevron-down'" aria-hidden="true"></i>
            </button>
            <div v-if="isGetOpen(item.id)" class="lsrc-get">
              <p class="adm-help">{{ $t('getVariables.source_help') }}</p>
              <GetVariablesConfig
                bare
                :model-value="getSourceGetDefaults(item.id)"
                :variable-names="getSourceGetVariables(item.id)"
                :input-id-prefix="`item-source-get-${item.id}`"
                @update:model-value="updateSourceGetDefaults(item, $event)"
                @submit="saveSourceGetDefaults(item)"
              />
              <div class="lsrc-get-foot">
                <small v-if="getSourceDetail(item.id)?.error" class="text-danger">
                  {{ getSourceDetail(item.id).error }}
                </small>
                <small v-else-if="getSourceDetail(item.id)?.saved" class="text-success">
                  <i class="bi bi-check2" aria-hidden="true"></i> {{ $t('edit.state.saved') }}
                </small>
                <button type="button" class="adm-btn is-soft" :disabled="getSourceDetail(item.id)?.saving"
                  @click="saveSourceGetDefaults(item)">
                  <i class="bi bi-save" aria-hidden="true"></i>{{ $t('save.label') }}
                </button>
              </div>
            </div>
          </template>
        </li>
      </ul>

      <div class="lsrc-add">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>
        <select v-model="selectedSource" class="adm-input" :disabled="!hasAvailableSources"
          :aria-label="$t('edit.linked_sources.pick')" @change="addItem">
          <option :value="''" disabled>
            {{ hasAvailableSources ? $t('edit.linked_sources.pick') : $t('edit.linked_sources.all_linked') }}
          </option>
          <option v-for="item in availableSources" :key="item.id" :value="item">#{{ item.id }} : {{ item.name }}</option>
        </select>
      </div>
    </div>
  </component>
  <SourcePreviewModal
    :show="isPreviewOpen"
    :sourceId="previewSourceId"
    :sourceName="previewSourceName"
    :sourceConfig="previewSourceConfig"
    @close="isPreviewOpen = false"
  />
</template>

<style scoped>
.lsrc-empty {
  margin: 0;
  padding: 1rem 1.15rem 0.25rem;
  color: var(--adm-soft);
  font-size: 0.9rem;
  font-style: italic;
}

.lsrc-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

/* Une source liée : une ligne de la carte, pas un bloc dans la carte. */
.lsrc {
  padding: 0.8rem 1.15rem 0.9rem;
  border-bottom: 1px solid var(--adm-line);
}

.lsrc-head {
  display: flex;
  align-items: center;
  gap: 0.6rem;
}

.lsrc-icon {
  display: inline-grid;
  flex: 0 0 auto;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border-radius: 0.6rem;
  background: rgba(16, 185, 129, 0.14);
  color: rgb(16, 185, 129);
  font-size: 0.95rem;
}

.lsrc-name {
  display: flex;
  flex: 1 1 auto;
  align-items: baseline;
  gap: 0.4rem;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--adm-ink);
  font-weight: 700;
  text-align: left;
}

.lsrc-name span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lsrc-name:hover span {
  color: rgb(16, 185, 129);
  text-decoration: underline;
}

.lsrc-name small {
  flex: 0 0 auto;
  color: var(--adm-soft);
  font-size: 0.75rem;
  font-weight: 600;
}

.lsrc-actions {
  display: flex;
  flex: 0 0 auto;
  gap: 0.25rem;
}

.lsrc-actions .adm-action {
  width: 1.9rem;
  height: 1.9rem;
  font-size: 0.8rem;
}

.lsrc-tokens {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  margin-top: 0.6rem;
}

.lsrc-token {
  display: flex;
  gap: 0.3rem;
}

.lsrc-token-code {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  min-width: 0;
  padding: 0.3rem 0.6rem;
  border: 1px solid transparent;
  border-radius: 0.5rem;
  background: var(--adm-fill);
  color: var(--adm-soft);
  text-align: left;
  transition: border-color 0.15s ease, color 0.15s ease;
}

.lsrc-token-code code {
  overflow: hidden;
  color: var(--adm-ink);
  font-size: 0.8rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lsrc-token-code:hover,
.lsrc-token-insert:hover {
  border-color: rgba(16, 185, 129, 0.55);
  color: rgb(16, 185, 129);
}

.lsrc-token-insert {
  flex: 0 0 auto;
  width: 2rem;
  border: 1px solid transparent;
  border-radius: 0.5rem;
  background: var(--adm-fill);
  color: var(--adm-soft);
  transition: border-color 0.15s ease, color 0.15s ease;
}

.lsrc-get-toggle {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  width: 100%;
  margin-top: 0.6rem;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--adm-soft);
  font-size: 0.82rem;
  font-weight: 600;
}

.lsrc-get-toggle:hover {
  color: var(--adm-ink);
}

.lsrc-get-toggle > .bi:last-child {
  margin-left: auto;
}

.lsrc-get {
  margin-top: 0.5rem;
}

.lsrc-get-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 0.6rem;
}

.lsrc-get-foot .adm-btn {
  margin-left: auto;
}

/* Lier une source : choisir dans la liste suffit. */
.lsrc-add {
  position: relative;
  padding: 0.8rem 1.15rem 1rem;
}

.lsrc-add > .bi {
  position: absolute;
  top: 50%;
  left: 1.95rem;
  color: var(--adm-soft);
  transform: translateY(-58%);
  pointer-events: none;
}

.lsrc-add .adm-input {
  width: 100%;
  padding-left: 2.2rem;
}
</style>
