<script setup>
import { computed, ref, inject, unref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import axios from 'axios';
import { Modal } from 'bootstrap';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import AdminPage from '@/components/admin/ui/AdminPage.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import SourcePreviewModal from './common/SourcePreviewModal.vue';
import BundleExportModal from './common/BundleExportModal.vue';
import BundleImportModal from './common/BundleImportModal.vue';
import { templateCatalog } from '@/templates/catalog.js';
import {
  createVisualItemParameters,
  serializeVisualItemParameters,
  parseItemParameters
} from '@/utils/itemTemplate.js';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const apiUrl = inject('apiUrl');
const parameter = inject('parameters');
const resolvedParameters = computed(() => unref(parameter) || {});

// Les quatre familles de contenu, une par onglet. `type` est le nom utilisé
// par l'API (/api/source, /api/item…), `color` la couleur de la famille.
const KINDS = {
  sources: {
    type: 'source', icon: 'bi bi-plug-fill', color: '16, 185, 129', hintKey: 'edit.source_hint',
    editRoute: (id) => ({ name: 'editsource', params: { sourceid: id } }),
  },
  items: {
    type: 'item', icon: 'bi bi-box-seam-fill', color: '59, 130, 246', hintKey: 'edit.item_hint',
    editRoute: (id) => ({ name: 'edititem', params: { itemid: id } }),
    previewRoute: (id) => ({ name: 'item', params: { itemid: id } }),
  },
  views: {
    type: 'view', icon: 'bi bi-grid-1x2-fill', color: '245, 158, 11', hintKey: 'edit.view_hint',
    editRoute: (id) => ({ name: 'editview', params: { viewid: id } }),
    previewRoute: (id) => ({ name: 'view', params: { viewid: id } }),
  },
  secrets: {
    type: 'secret', icon: 'bi bi-shield-lock-fill', color: '139, 92, 246', hintKey: 'edit.secrets_sources_hint',
  },
};

const SOURCE_TYPES = [
  { type: 'file', icon: 'bi bi-file-earmark-text-fill' },
  { type: 'url', icon: 'bi bi-globe2' },
  { type: 'database', icon: 'bi bi-database-fill' },
  { type: 'text', icon: 'bi bi-blockquote-left' },
  { type: 'execute', icon: 'bi bi-terminal-fill' },
];

const collections = {
  sources: ref(null),
  items: ref(null),
  views: ref(null),
  secrets: ref(null),
};

// L'API renvoie tantôt un tableau, tantôt un objet indexé par identifiant.
const toArray = (collection) => {
  if (!collection) return [];
  return Array.isArray(collection) ? collection : Object.values(collection);
};

const apiError = ref(null);
const reportError = (error, fallback = t('edit.error_unknown')) => {
  apiError.value = error.response?.data?.message || error.message || fallback;
  console.error(error);
};

const ENDPOINTS = {
  sources: 'sources?full=true',
  items: 'items?full=true',
  views: 'views',
  secrets: 'secrets',
};

const fetchKind = (kind) => axios.get(`${apiUrl}/${ENDPOINTS[kind]}`)
  .then((response) => { collections[kind].value = response.data; })
  .catch((error) => reportError(error));

const fetchAll = () => Object.keys(KINDS).forEach(fetchKind);

// État du connecteur Git : les entités en conflit portent un marqueur qui
// renvoie vers l'onglet d'arbitrage. Une erreur (connecteur absent, réseau)
// laisse simplement l'éditeur sans marqueur.
const syncStatus = ref(null);
const fetchSyncStatus = async () => {
  try {
    const response = await axios.get(`${apiUrl}/connector/git/status`);
    syncStatus.value = response.data;
  } catch (error) {
    syncStatus.value = null;
  }
};
const syncConflictKeys = computed(() =>
  new Set((syncStatus.value?.conflicts || []).map((conflict) => `${conflict.kind}:${conflict.id}`))
);
const syncConflictCount = computed(() => syncConflictKeys.value.size);
const syncConflictsRoute = { name: 'admin', params: { page: 'connectors' }, query: { connector: 'git' } };

// ---- Onglets, recherche, filtres ----

const canManageSecrets = computed(() => !!resolvedParameters.value.enableSecret);
// L'onglet des secrets reste visible tant qu'il en existe, même désactivés.
const showSecretsTab = computed(() => canManageSecrets.value || toArray(collections.secrets.value).length > 0);

const tabs = computed(() => Object.keys(KINDS)
  .filter((kind) => kind !== 'secrets' || showSecretsTab.value)
  .map((kind) => ({ id: kind, ...KINDS[kind], count: toArray(collections[kind].value).length })));

// Seules les clés propres de KINDS sont admises : `?tab=constructor` ou
// `?tab=__proto__` passeraient un simple test de présence.
const activeTab = ref(Object.hasOwn(KINDS, route.query.tab) ? route.query.tab : 'sources');
const activeKind = computed(() => KINDS[activeTab.value]);
const searchQuery = ref('');
const selectedSourceType = ref('all');

// L'onglet est gardé dans l'adresse : recharger la page rouvre la même liste.
// On réécrit l'adresse sans passer par le routeur : App.vue remonte la page à
// chaque changement de route (clé `route.fullPath`), ce qui ferait disparaître
// puis réapparaître tout l'écran à chaque clic sur un onglet.
watch(activeTab, (tab) => {
  const { href } = router.resolve({ query: { ...route.query, tab } });
  window.history.replaceState(window.history.state, '', href);
});

const canAdd = computed(() => activeTab.value !== 'secrets' || canManageSecrets.value);

function describeSource(source) {
  if (!source.json) return { src: '', badge: t('edit.source_types.unknown'), detail: t('edit.source_details.none') };
  try {
    const parsed = JSON.parse(source.json);
    const src = parsed.src || 'file';
    const format = String(parsed.type || 'json').toUpperCase();
    let detail = '';
    if (src === 'file') {
      detail = parsed.path ? parsed.path.split('/').pop() : t('edit.source_details.local');
    } else if (src === 'url') {
      detail = parsed.path ? parsed.path.replace(/^https?:\/\//, '').split('/')[0] : t('edit.source_details.external');
    } else if (src === 'database') {
      detail = format;
    } else if (src === 'text') {
      detail = t('edit.source_details.static');
    }
    const known = SOURCE_TYPES.find((entry) => entry.type === src);
    return { src, badge: known ? t(`edit.source_types.${src}`) : src, badgeIcon: known?.icon, detail };
  } catch (error) {
    return { src: '', badge: t('edit.source_types.unknown'), detail: t('edit.source_details.invalid') };
  }
}

function describeItem(item) {
  const parsed = parseItemParameters(item.parameters);
  if (parsed.mode === 'visual') {
    const template = templateCatalog.find((entry) => entry.key === parsed.templateKey);
    return {
      badge: t('edit.item_modes.visual'),
      badgeIcon: 'bi bi-palette-fill',
      detail: template ? template.name : parsed.templateKey,
    };
  }
  return {
    badge: t('edit.item_modes.free'),
    badgeIcon: 'bi bi-code-slash',
    badgeColor: TONES.off,
    detail: t('edit.item_modes.free_detail'),
  };
}

function describeView(view) {
  let count = 0;
  try {
    const parsed = JSON.parse(view.parameters || 'null');
    if (Array.isArray(parsed)) count = parsed.length;
    else if (Array.isArray(parsed?.items)) count = parsed.items.length;
  } catch (error) {
    count = 0;
  }
  return { badge: t('edit.view_items', { count }), badgeIcon: 'bi bi-box-seam' };
}

const DESCRIBERS = {
  sources: describeSource,
  items: describeItem,
  views: describeView,
  secrets: () => ({ detail: '••••••••' }),
};

// Toutes les lignes de l'onglet courant, décrites une fois pour toutes.
const allRows = computed(() => {
  const kind = activeTab.value;
  const type = KINDS[kind].type;
  return toArray(collections[kind].value).map((entity) => ({
    id: entity.id,
    name: entity.name,
    entity,
    conflict: syncConflictKeys.value.has(`${type}:${entity.id}`),
    ...DESCRIBERS[kind](entity),
  }));
});

const sourceTypeFilters = computed(() => {
  if (activeTab.value !== 'sources') return [];
  return SOURCE_TYPES
    .map((entry) => ({ ...entry, count: allRows.value.filter((row) => row.src === entry.type).length }))
    .filter((entry) => entry.count > 0);
});

const rows = computed(() => {
  let list = allRows.value;
  if (activeTab.value === 'sources' && selectedSourceType.value !== 'all') {
    list = list.filter((row) => row.src === selectedSourceType.value);
  }
  const query = searchQuery.value.toLowerCase().trim();
  if (!query) return list;
  return list.filter((row) => row.name?.toLowerCase().includes(query) || String(row.id).includes(query));
});

const isLoaded = computed(() => collections[activeTab.value].value !== null);
const isFiltered = computed(() => allRows.value.length > 0 && rows.value.length === 0);

function resetFilters() {
  searchQuery.value = '';
  selectedSourceType.value = 'all';
}

// ---- Aperçu, export, import ----

const previewSourceId = ref(null);
const previewSourceName = ref('');
const isPreviewOpen = ref(false);

function openSourcePreview(row) {
  previewSourceId.value = row.id;
  previewSourceName.value = row.name;
  isPreviewOpen.value = true;
}

const isExportOpen = ref(false);
const isImportOpen = ref(false);
// exportSeed pré-sélectionne une entité : null ouvre le catalogue complet.
const exportSeed = ref(null);

function openExport(seed = null) {
  exportSeed.value = seed;
  isExportOpen.value = true;
}

// ---- Création ----

const addModal = ref(null);
const newName = ref('');
const newSecretValue = ref('');
const newItemMode = ref('free');
const newItemTemplateKey = ref(templateCatalog[0]?.key || '');
const isAdding = ref(false);

const selectedNewItemTemplate = computed(() => (
  templateCatalog.find((template) => template.key === newItemTemplateKey.value) || templateCatalog[0] || null
));

const canSubmitAdd = computed(() => {
  if (!newName.value.trim() || isAdding.value) return false;
  return activeKind.value.type !== 'secret' || !!newSecretValue.value;
});

function resetAddForm() {
  newName.value = '';
  newSecretValue.value = '';
  newItemMode.value = 'free';
  newItemTemplateKey.value = templateCatalog[0]?.key || '';
}

const hideModal = (element) => Modal.getOrCreateInstance(element.value).hide();

async function submitAdd() {
  if (!canSubmitAdd.value) return;
  const kind = activeTab.value;
  const { type, editRoute } = KINDS[kind];
  const payload = { name: newName.value.trim() };
  if (type === 'secret') {
    payload.secret = newSecretValue.value;
  } else if (type === 'item' && newItemMode.value === 'visual' && selectedNewItemTemplate.value) {
    payload.parameters = serializeVisualItemParameters(
      createVisualItemParameters(selectedNewItemTemplate.value)
    );
  }

  isAdding.value = true;
  try {
    const response = await axios.post(`${apiUrl}/${type}`, payload);
    hideModal(addModal);
    resetAddForm();
    // L'API renvoie l'identifiant créé (handlers.SourceUpdate, ItemUpdate,
    // ViewAdd) : on ouvre directement l'écran d'édition du nouvel élément.
    const id = Number(response.data);
    if (editRoute && Number.isInteger(id) && id > 0) {
      router.push(editRoute(id));
    } else {
      fetchKind(kind);
    }
  } catch (error) {
    hideModal(addModal);
    reportError(error);
  } finally {
    isAdding.value = false;
  }
}

// ---- Duplication ----

const toDuplicate = ref({ kind: 'sources', id: null, name: '' });

// Pré-remplit « nom_1 », ou « nom_2 »… si déjà pris.
function openDuplicate(row) {
  const names = new Set(allRows.value.map((entry) => entry.name));
  let index = 1;
  while (names.has(`${row.name}_${index}`)) index++;
  toDuplicate.value = { kind: activeTab.value, id: row.id, name: `${row.name}_${index}` };
}

function submitDuplicate() {
  const { kind, id } = toDuplicate.value;
  const name = toDuplicate.value.name.trim();
  if (!name) return;
  axios.post(`${apiUrl}/${KINDS[kind].type}/${id}/duplicate`, { name })
    .then(() => fetchKind(kind))
    .catch((error) => {
      if (error.response?.status === 409) {
        apiError.value = t('edit.duplicate_name_taken', { name });
      } else {
        reportError(error);
      }
    });
}

// ---- Suppression ----

const toDelete = ref({ kind: 'sources', id: null, name: '' });

function openDelete(row) {
  toDelete.value = { kind: activeTab.value, id: row.id, name: row.name };
}

function submitDelete() {
  const { kind, id } = toDelete.value;
  axios.delete(`${apiUrl}/${KINDS[kind].type}/${id}`)
    .then(() => fetchKind(kind))
    .catch((error) => reportError(error));
}

// ---- Modification d'un secret ----

const editSecret = ref({ id: null, name: '', secret: null });

function openEditSecret(row) {
  editSecret.value = { id: row.id, name: row.name, secret: null };
}

function submitEditSecret() {
  if (!canManageSecrets.value || !editSecret.value.name.trim()) return;
  axios.put(`${apiUrl}/secret/${editSecret.value.id}`, {
    name: editSecret.value.name.trim(),
    secret: editSecret.value.secret,
  })
    .then(() => fetchKind('secrets'))
    .catch((error) => reportError(error));
}

fetchAll();
fetchSyncStatus();
</script>

<template>
  <section class="adm is-single is-wide">
    <AdminPage :title="$t('menu.edit')" :subtitle="$t('edit.subtitle')" icon="bi bi-vector-pen"
      :color="activeKind.color">
      <template #side>
        <RouterLink v-if="syncConflictCount > 0" :to="syncConflictsRoute" class="adm-pill"
          :style="{ '--adm-c': TONES.warn }" :title="$t('edit.sync.conflict')">
          <i class="bi bi-git" aria-hidden="true"></i>{{ $t('edit.sync.conflicts', { count: syncConflictCount }) }}
        </RouterLink>
        <!-- Export et import portent sur tout le contenu, pas sur l'onglet courant. -->
        <button type="button" class="adm-btn is-plain" @click="openExport()">
          <i class="bi bi-box-arrow-down"></i>{{ $t('edit.bundle.export.header') }}
        </button>
        <button type="button" class="adm-btn is-plain" @click="isImportOpen = true">
          <i class="bi bi-box-arrow-in-up"></i>{{ $t('edit.bundle.import.header') }}
        </button>
      </template>

      <div v-if="apiError" class="adm-banner is-danger" role="alert">
        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
        <span class="flex-grow-1">{{ apiError }}</span>
        <button type="button" class="btn-close" :aria-label="$t('global.close')" @click="apiError = null"></button>
      </div>

      <AdminCard flush>
        <template #tools>
          <div class="adm-filters" role="tablist">
            <button v-for="tab in tabs" :key="tab.id" type="button" role="tab"
              :class="{ 'is-active': activeTab === tab.id }" :aria-selected="activeTab === tab.id"
              :title="$t(tab.hintKey)" @click="activeTab = tab.id">
              <i :class="tab.icon" aria-hidden="true"></i>{{ $t(`edit.${tab.id}`) }}
              <span class="adm-count">{{ tab.count }}</span>
            </button>
          </div>
          <div class="adm-toolbar-end">
            <label class="adm-search">
              <i class="bi bi-search" aria-hidden="true"></i>
              <input v-model="searchQuery" type="search" :placeholder="$t('edit.search')"
                :aria-label="$t('edit.search')">
            </label>
            <button v-if="canAdd" type="button" class="adm-btn is-primary" data-bs-toggle="modal"
              data-bs-target="#EditAdd">
              <i class="bi bi-plus-lg"></i>{{ $t(`edit.new.${activeKind.type}`) }}
            </button>
          </div>
        </template>

        <!-- Sous-filtre : nature de la source -->
        <div v-if="sourceTypeFilters.length > 1" class="adm-subbar">
          <div class="adm-filters is-small" role="group" :aria-label="$t('edit.columns.type')">
            <button type="button" :class="{ 'is-active': selectedSourceType === 'all' }"
              @click="selectedSourceType = 'all'">
              {{ $t('edit.source_types.all') }}<span class="adm-count">{{ allRows.length }}</span>
            </button>
            <button v-for="entry in sourceTypeFilters" :key="entry.type" type="button"
              :class="{ 'is-active': selectedSourceType === entry.type }" @click="selectedSourceType = entry.type">
              <i :class="entry.icon" aria-hidden="true"></i>{{ $t(`edit.source_types.${entry.type}`) }}
              <span class="adm-count">{{ entry.count }}</span>
            </button>
          </div>
        </div>

        <div v-if="activeTab === 'secrets' && !canManageSecrets" class="adm-banner is-warning m-3">
          <i class="bi bi-shield-slash" aria-hidden="true"></i>
          <span>{{ $t('edit.secrets_disabled_help') }}</span>
        </div>

        <div v-if="!isLoaded" class="adm-empty">
          <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
        </div>

        <div v-else-if="isFiltered" class="adm-empty">
          <span class="adm-empty-icon"><i class="bi bi-search" aria-hidden="true"></i></span>
          <p class="adm-empty-text">{{ $t('edit.empty.filtered') }}</p>
          <button type="button" class="adm-btn is-plain mt-2" @click="resetFilters">
            <i class="bi bi-x-lg"></i>{{ $t('edit.empty.reset') }}
          </button>
        </div>

        <div v-else-if="!rows.length" class="adm-empty">
          <span class="adm-empty-icon"><i :class="activeKind.icon" aria-hidden="true"></i></span>
          <p class="adm-empty-text">{{ $t(`edit.empty.${activeKind.type}`) }}</p>
          <button v-if="canAdd" type="button" class="adm-btn is-primary mt-2" data-bs-toggle="modal"
            data-bs-target="#EditAdd">
            <i class="bi bi-plus-lg"></i>{{ $t(`edit.new.${activeKind.type}`) }}
          </button>
        </div>

        <div v-else class="adm-table-wrap">
          <table class="adm-table">
            <thead>
              <tr>
                <th scope="col">{{ $t('edit.name') }}</th>
                <th scope="col">{{ $t('edit.columns.detail') }}</th>
                <th scope="col" class="is-end">{{ $t('edit.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.id">
                <td>
                  <div class="adm-identity">
                    <span class="adm-tree-icon is-small" aria-hidden="true"><i :class="activeKind.icon"></i></span>
                    <span>
                      <!-- Le nom ouvre l'écran d'édition. -->
                      <RouterLink v-if="activeKind.editRoute" :to="activeKind.editRoute(row.id)"
                        class="adm-identity-name adm-rowlink">{{ row.name }}</RouterLink>
                      <button v-else-if="canManageSecrets" type="button" class="adm-identity-name adm-rowlink"
                        data-bs-toggle="modal" data-bs-target="#EditSecret" @click="openEditSecret(row)">
                        {{ row.name }}
                      </button>
                      <span v-else class="adm-identity-name">{{ row.name }}</span>
                      <span class="adm-identity-meta">ID {{ row.id }}</span>
                    </span>
                    <RouterLink v-if="row.conflict" :to="syncConflictsRoute" class="adm-pill"
                      :style="{ '--adm-c': TONES.warn }" :title="$t('edit.sync.conflict')">
                      <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>Git
                    </RouterLink>
                  </div>
                </td>
                <td>
                  <span v-if="row.badge" class="adm-pill"
                    :style="row.badgeColor ? { '--adm-c': row.badgeColor } : null">
                    <i v-if="row.badgeIcon" :class="row.badgeIcon" aria-hidden="true"></i>{{ row.badge }}
                  </span>
                  <span v-if="row.detail" class="adm-row-detail" :title="row.detail">{{ row.detail }}</span>
                </td>
                <td class="is-end">
                  <div class="adm-row-actions">
                    <RouterLink v-if="activeKind.editRoute" :to="activeKind.editRoute(row.id)" class="adm-action"
                      :title="$t('global.edit')" :aria-label="$t('global.edit')">
                      <i class="bi bi-pencil"></i>
                    </RouterLink>
                    <button v-else type="button" class="adm-action"
                      :title="canManageSecrets ? $t('global.edit') : $t('edit.secrets_edit_disabled')"
                      :aria-label="$t('global.edit')" :disabled="!canManageSecrets"
                      :data-bs-toggle="canManageSecrets ? 'modal' : null"
                      :data-bs-target="canManageSecrets ? '#EditSecret' : null" @click="openEditSecret(row)">
                      <i class="bi bi-pencil"></i>
                    </button>

                    <button v-if="activeTab === 'sources'" type="button" class="adm-action"
                      :title="$t('global.preview')" :aria-label="$t('global.preview')"
                      @click="openSourcePreview(row)">
                      <i class="bi bi-eye"></i>
                    </button>
                    <RouterLink v-else-if="activeKind.previewRoute" :to="activeKind.previewRoute(row.id)"
                      target="_blank" class="adm-action" :title="$t('global.preview')"
                      :aria-label="$t('global.preview')">
                      <i class="bi bi-eye"></i>
                    </RouterLink>

                    <button v-if="activeTab !== 'secrets'" type="button" class="adm-action"
                      :title="$t('global.duplicate')" :aria-label="$t('global.duplicate')" data-bs-toggle="modal"
                      data-bs-target="#EditDuplicate" @click="openDuplicate(row)">
                      <i class="bi bi-copy"></i>
                    </button>
                    <button type="button" class="adm-action" :title="$t('edit.bundle.exportentity')"
                      :aria-label="$t('edit.bundle.exportentity')"
                      @click="openExport({ type: activeKind.type, name: row.name })">
                      <i class="bi bi-box-arrow-down"></i>
                    </button>
                    <button type="button" class="adm-action is-danger" :title="$t('global.remove')"
                      :aria-label="$t('global.remove')" data-bs-toggle="modal" data-bs-target="#EditDelete"
                      @click="openDelete(row)">
                      <i class="bi bi-trash3"></i>
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </AdminCard>

      <!-- Création : une seule fenêtre, pour la famille de l'onglet courant -->
      <div id="EditAdd" ref="addModal" class="modal fade adm-modal" tabindex="-1" aria-labelledby="EditAddLabel"
        aria-hidden="true">
        <div class="modal-dialog modal-dialog-centered">
          <form class="modal-content" @submit.prevent="submitAdd">
            <div class="modal-header">
              <span class="adm-modal-icon"><i :class="activeKind.icon" aria-hidden="true"></i></span>
              <div class="flex-grow-1">
                <h2 id="EditAddLabel" class="modal-title">{{ $t(`edit.new.${activeKind.type}`) }}</h2>
                <p class="adm-modal-sub">{{ $t(activeKind.hintKey) }}</p>
              </div>
              <button type="button" class="btn-close" data-bs-dismiss="modal"
                :aria-label="$t('global.close')"></button>
            </div>
            <div class="modal-body adm-form">
              <div class="adm-field">
                <label class="adm-label" for="EditAddName">{{ $t('edit.name') }}</label>
                <input id="EditAddName" v-model="newName" type="text" class="adm-input" autocomplete="off" required>
                <p class="adm-help">
                  {{ $t(activeKind.type === 'secret' ? 'edit.modal_add_secret_name_help' : 'edit.modal_add_generic_name_help') }}
                </p>
              </div>

              <div v-if="activeKind.type === 'secret'" class="adm-field">
                <label class="adm-label" for="EditAddSecret">{{ $t('edit.secret_value') }}</label>
                <input id="EditAddSecret" v-model="newSecretValue" type="password" class="adm-input"
                  autocomplete="new-password" required>
                <p class="adm-help">{{ $t('edit.modal_add_secret_note') }}</p>
              </div>

              <template v-if="activeKind.type === 'item'">
                <div class="adm-field">
                  <span class="adm-label">{{ $t('edit.item_creation.type_label') }}</span>
                  <div class="adm-options" role="group" :aria-label="$t('edit.item_creation.type_label')">
                    <button type="button" class="adm-option" :class="{ 'is-active': newItemMode === 'free' }"
                      :aria-pressed="newItemMode === 'free'" @click="newItemMode = 'free'">
                      <i class="bi bi-code-slash" aria-hidden="true"></i>
                      <span>
                        <strong>{{ $t('edit.item_creation.free') }}</strong>
                        <small>{{ $t('edit.item_creation.free_help') }}</small>
                      </span>
                    </button>
                    <button type="button" class="adm-option" :class="{ 'is-active': newItemMode === 'visual' }"
                      :aria-pressed="newItemMode === 'visual'" @click="newItemMode = 'visual'">
                      <i class="bi bi-palette-fill" aria-hidden="true"></i>
                      <span>
                        <strong>{{ $t('edit.item_creation.visual') }}</strong>
                        <small>{{ $t('edit.item_creation.visual_help') }}</small>
                      </span>
                    </button>
                  </div>
                </div>
                <div v-if="newItemMode === 'visual'" class="adm-field">
                  <label class="adm-label" for="EditAddTemplate">{{ $t('edit.item_creation.template_label') }}</label>
                  <select id="EditAddTemplate" v-model="newItemTemplateKey" class="adm-input">
                    <option v-for="template in templateCatalog" :key="`${template.key}:${template.major}`"
                      :value="template.key">
                      {{ template.name }}
                    </option>
                  </select>
                </div>
              </template>
            </div>
            <div class="modal-footer">
              <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">{{ $t('global.cancel') }}</button>
              <button type="submit" class="adm-btn is-primary" :disabled="!canSubmitAdd">
                <i class="bi bi-plus-lg"></i>{{ $t('edit.add') }}
              </button>
            </div>
          </form>
        </div>
      </div>

      <!-- Duplication -->
      <div id="EditDuplicate" class="modal fade adm-modal" tabindex="-1" aria-labelledby="EditDuplicateLabel"
        aria-hidden="true" :style="{ '--adm-c': KINDS[toDuplicate.kind].color }">
        <div class="modal-dialog modal-dialog-centered">
          <div class="modal-content">
            <div class="modal-header">
              <span class="adm-modal-icon"><i class="bi bi-copy" aria-hidden="true"></i></span>
              <div class="flex-grow-1">
                <h2 id="EditDuplicateLabel" class="modal-title">
                  {{ $t('global.duplicate') }} : {{ $t(`edit.kinds.${KINDS[toDuplicate.kind].type}`) }}
                </h2>
              </div>
              <button type="button" class="btn-close" data-bs-dismiss="modal"
                :aria-label="$t('global.close')"></button>
            </div>
            <div class="modal-body adm-form">
              <div class="adm-field">
                <label class="adm-label" for="EditDuplicateName">{{ $t('edit.name') }}</label>
                <input id="EditDuplicateName" v-model="toDuplicate.name" type="text" class="adm-input"
                  autocomplete="off">
                <p class="adm-help">{{ $t('edit.modal_duplicate_note') }} {{ $t('edit.modal_duplicate_name_help') }}</p>
              </div>
            </div>
            <div class="modal-footer">
              <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">{{ $t('global.cancel') }}</button>
              <button type="button" class="adm-btn is-primary" :disabled="!toDuplicate.name.trim()"
                data-bs-dismiss="modal" @click="submitDuplicate">
                <i class="bi bi-copy"></i>{{ $t('global.duplicate') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Suppression -->
      <div id="EditDelete" class="modal fade adm-modal is-danger" tabindex="-1" aria-labelledby="EditDeleteLabel"
        aria-hidden="true">
        <div class="modal-dialog modal-dialog-centered">
          <div class="modal-content">
            <div class="modal-header">
              <span class="adm-modal-icon"><i class="bi bi-trash3-fill" aria-hidden="true"></i></span>
              <div class="flex-grow-1">
                <h2 id="EditDeleteLabel" class="modal-title">
                  {{ $t('global.remove') }} : {{ $t(`edit.kinds.${KINDS[toDelete.kind].type}`) }}
                </h2>
                <p class="adm-modal-sub">{{ toDelete.name }} · ID {{ toDelete.id }}</p>
              </div>
              <button type="button" class="btn-close" data-bs-dismiss="modal"
                :aria-label="$t('global.close')"></button>
            </div>
            <div class="modal-body">
              <p class="adm-note mb-0">
                <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                <span>{{ $t('edit.modal_delete_warning') }}</span>
              </p>
            </div>
            <div class="modal-footer">
              <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">{{ $t('global.cancel') }}</button>
              <button type="button" class="adm-btn is-danger" data-bs-dismiss="modal" @click="submitDelete">
                <i class="bi bi-trash3"></i>{{ $t('global.remove') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Modification d'un secret -->
      <div id="EditSecret" class="modal fade adm-modal" tabindex="-1" aria-labelledby="EditSecretLabel"
        aria-hidden="true" :style="{ '--adm-c': KINDS.secrets.color }">
        <div class="modal-dialog modal-dialog-centered">
          <div class="modal-content">
            <div class="modal-header">
              <span class="adm-modal-icon"><i class="bi bi-shield-lock-fill" aria-hidden="true"></i></span>
              <div class="flex-grow-1">
                <h2 id="EditSecretLabel" class="modal-title">{{ $t('edit.modal_edit_secret_title') }}</h2>
                <p class="adm-modal-sub">{{ $t('edit.secrets_sources_hint') }}</p>
              </div>
              <button type="button" class="btn-close" data-bs-dismiss="modal"
                :aria-label="$t('global.close')"></button>
            </div>
            <div class="modal-body adm-form">
              <div class="adm-field">
                <label class="adm-label" for="EditSecretName">{{ $t('edit.name') }}</label>
                <input id="EditSecretName" v-model="editSecret.name" type="text" class="adm-input" autocomplete="off">
                <p class="adm-help">{{ $t('edit.modal_edit_secret_name_help') }}</p>
              </div>
              <div class="adm-field">
                <label class="adm-label" for="EditSecretValue">{{ $t('edit.secret_value') }}</label>
                <input id="EditSecretValue" v-model="editSecret.secret" type="password" class="adm-input"
                  autocomplete="new-password">
                <p class="adm-help">{{ $t('edit.modal_edit_secret_value_help') }}</p>
              </div>
            </div>
            <div class="modal-footer">
              <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">{{ $t('global.cancel') }}</button>
              <button type="button" class="adm-btn is-primary"
                :disabled="!canManageSecrets || !editSecret.name.trim()" data-bs-dismiss="modal"
                @click="submitEditSecret">
                <i class="bi bi-check-lg"></i>{{ $t('global.edit') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </AdminPage>

    <SourcePreviewModal :show="isPreviewOpen" :sourceId="previewSourceId" :sourceName="previewSourceName"
      @close="isPreviewOpen = false" />

    <BundleExportModal :show="isExportOpen" :seed="exportSeed" @close="isExportOpen = false" />
    <BundleImportModal :show="isImportOpen" @close="isImportOpen = false" @imported="fetchAll" />
  </section>
</template>
