<script setup>
import { computed, ref, onMounted, inject, watch, provide } from 'vue';
import axios from 'axios';
import { useRoute, useRouter } from 'vue-router';
import Grid from './view/grid.vue';
import Row from './view/row.vue';
import AdminPage from '@/components/admin/ui/AdminPage.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import EditTitle from './common/EditTitle.vue';
import EditSaveBar from './common/EditSaveBar.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import AdminDialog from '@/components/admin/ui/AdminDialog.vue';

const route = useRoute();
const router = useRouter();
const goBack = () => router.push({ name: 'edit', query: { tab: 'views' } });
const apiUrl = inject('apiUrl');
const save = inject('save');
const viewInfo = ref(null);
const defaultParameters = () => ({ version: 2, float: false, items: [] });
const parameters = ref(defaultParameters());
const availableItems = ref([]);
const showJsonModal = ref(false);
const viewMode = ref(2);
const isLoading = ref(false);
const loadError = ref('');
const initialState = ref({ viewInfo: null, parameters: null });

save.value.safe();

provide('parameters', parameters);
provide('availableItems', availableItems);
provide('viewInfo', viewInfo);

const jsonEdit = ref('');
const jsonCopied = ref(false);

async function copyJson() {
  try {
    await navigator.clipboard.writeText(jsonEdit.value);
    jsonCopied.value = true;
    setTimeout(() => { jsonCopied.value = false; }, 1500);
  } catch (error) {
    console.error('Unable to copy the view JSON', error);
  }
}

const cloneData = (value) => JSON.parse(JSON.stringify(value ?? null));

const itemsCount = computed(() => {
  const items = parameters.value?.items;

  if (!Array.isArray(items)) {
    return 0;
  }

  // In row mode, `items` is an array of rows (arrays). In grid mode, each entry is one widget.
  return items.reduce((total, entry) => total + (Array.isArray(entry) ? entry.length : 1), 0);
});

const hasPendingChanges = computed(() => {
  if (!viewInfo.value || !initialState.value.viewInfo) {
    return false;
  }

  return (
    JSON.stringify(viewInfo.value) !== JSON.stringify(initialState.value.viewInfo) ||
    JSON.stringify(parameters.value) !== JSON.stringify(initialState.value.parameters)
  );
});

const setInitialState = () => {
  initialState.value = {
    viewInfo: cloneData(viewInfo.value),
    parameters: cloneData(parameters.value)
  };
};

// Passer de la grille aux rangées aplatit la mise en page : hauteurs,
// positions libres et réglages par objet sont perdus. On le dit avant.
const showRowsConfirm = ref(false);

const requestMode = (mode) => {
  if (mode === viewMode.value) return;
  if (mode === 1 && itemsCount.value > 0) {
    showRowsConfirm.value = true;
    return;
  }
  viewMode.value = mode;
};

const confirmRowsMode = () => {
  showRowsConfirm.value = false;
  viewMode.value = 1;
};

const openJsonModal = () => {
  jsonEdit.value = JSON.stringify(parameters.value ?? {}, null, 2);
  showJsonModal.value = true;
};

watch(showJsonModal, (isOpen) => {
  if (isOpen) {
    jsonEdit.value = JSON.stringify(parameters.value ?? {}, null, 2);
  }
});

watch(
  () => parameters.value?.version,
  (nextVersion) => {
    if (nextVersion === 1 || nextVersion === 2) {
      viewMode.value = nextVersion;
    }
  }
);

watch(hasPendingChanges, (dirty) => {
  if (!save.value.show || !viewInfo.value) {
    return;
  }

  if (dirty) {
    save.value.status.saveable();
  } else {
    save.value.status.show();
  }
});

async function fetchViewInfo() {
  try {
    const response = await axios.get(`${apiUrl}/view/${route.params.viewid}`);
    viewInfo.value = response.data;

    if (response.data.parameters) {
      try {
        const parsed = JSON.parse(response.data.parameters);

        if (typeof parsed?.version !== 'undefined') {
          parameters.value = parsed;
          viewMode.value = parsed.version;
        } else if (Array.isArray(parsed)) {
          parameters.value = { version: 1, items: parsed };
          viewMode.value = 1;
        } else {
          parameters.value = defaultParameters();
          viewMode.value = 2;
        }
      } catch (error) {
        console.error('Invalid view parameters payload', error);
        parameters.value = defaultParameters();
        viewMode.value = 2;
      }
    } else {
      // Default values if no parameters
      parameters.value = defaultParameters();
      viewMode.value = 2;
    }
  } catch (error) {
    viewInfo.value = null;
    loadError.value = error.response?.data?.message || 'Error while fetching view info';
    console.error('Error while fetching view info', error);
  }
}

async function fetchItems() {
  await axios.get(`${apiUrl}/items`)
    .then(function (response) {
      if (response.data) {
        availableItems.value = response.data;
      }
    })
    .catch(function (error) {
      console.error('Error while fetching items', error);
    });
}

const updateView = async () => {
  if (!viewInfo.value) return;
  try {
    await axios.post(`${apiUrl}/view`, {
      id: viewInfo.value.id,
      name: viewInfo.value.name,
      parameters: JSON.stringify(parameters.value)
    });
    setInitialState();
    save.value.status.show();
    return true;
  } catch (error) {
    console.error('Error while saving', error);
    save.value.status.error();
    return false;
  }
};

// L'aperçu ouvre la vue enregistrée : avec des modifications en attente, on
// enregistre d'abord pour ne pas montrer l'ancienne version.
const isSavingForPreview = ref(false);

const openPreview = async () => {
  if (!viewInfo.value) return;
  // Ouvert dans le geste de clic, sinon le navigateur bloque le nouvel onglet.
  const tab = window.open('', '_blank');
  if (hasPendingChanges.value) {
    isSavingForPreview.value = true;
    const saved = await updateView();
    isSavingForPreview.value = false;
    if (!saved) {
      tab?.close();
      return;
    }
  }
  const { href } = router.resolve({ name: 'view', params: { viewid: viewInfo.value.id } });
  if (tab) {
    tab.location.href = new URL(href, window.location.href).href;
  }
};

const loadViewEditor = async () => {
  isLoading.value = true;
  loadError.value = '';

  await fetchItems();
  await fetchViewInfo();

  if (!loadError.value) {
    setInitialState();
    save.value.status.show();
  }

  isLoading.value = false;
};

onMounted(async () => {
  save.value.function = updateView;
  await loadViewEditor();
});
</script>

<template>
  <section class="adm adm-scope is-single is-wide admin-edit-view-page">
    <AdminPage compact :title="viewInfo?.name || $t('editview.header')" :subtitle="$t('editview.subtitle')"
      icon="bi bi-grid-1x2-fill" color="245, 158, 11" :back="$t('menu.edit')" @back="goBack">
      <template v-if="viewInfo" #title>
        <EditTitle v-model="viewInfo.name" />
      </template>
      <template v-if="viewInfo" #side>
        <span class="adm-pill" :style="{ '--adm-c': TONES.off }">ID {{ viewInfo.id }}</span>
        <span class="adm-pill">{{ $t('edit.view_items', { count: itemsCount }) }}</span>
        <EditSaveBar part="state" :dirty="hasPendingChanges" />
        <EditSaveBar :dirty="hasPendingChanges" />
      </template>

      <div v-if="isLoading" class="adm-skeleton" role="status" :aria-label="$t('editview.loading')"></div>

      <div v-else-if="loadError" class="adm-banner is-danger" role="alert">
        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
        <div class="flex-grow-1">
          <strong>{{ $t('editview.loaderror') }}</strong>
          <div>{{ loadError }}</div>
        </div>
        <button type="button" class="adm-btn" @click="loadViewEditor()">
          <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ $t('editview.retry') }}
        </button>
      </div>

      <AdminCard v-else-if="viewInfo" flush :title="$t('editview.config_title')" :hint="$t('editview.config_help')"
        class="admin-edit-view-editor-panel">
        <template #tools>
          <div class="adm-filters" role="group" :aria-label="$t('editview.mode')">
            <button type="button" :class="{ 'is-active': viewMode === 2 }" :aria-pressed="viewMode === 2"
              @click="requestMode(2)">
              <i class="bi bi-grid-3x3-gap-fill" aria-hidden="true"></i>{{ $t('editview.mode_grid') }}
            </button>
            <button type="button" :class="{ 'is-active': viewMode === 1 }" :aria-pressed="viewMode === 1"
              @click="requestMode(1)">
              <i class="bi bi-list-ul" aria-hidden="true"></i>{{ $t('editview.mode_row') }}
            </button>
          </div>
          <div class="adm-toolbar-end">
            <button type="button" class="adm-btn is-soft" @click="openJsonModal">
              <i class="bi bi-code-slash" aria-hidden="true"></i>JSON
            </button>
            <button type="button" class="adm-btn is-primary" :disabled="isSavingForPreview" @click="openPreview">
              <i class="bi bi-eye-fill" aria-hidden="true"></i>
              {{ hasPendingChanges ? $t('global.save_and_preview') : $t('global.preview') }}
            </button>
          </div>
        </template>

        <div class="admin-edit-view-workspace p-3">
          <Grid v-if="viewMode === 2" />
          <Row v-else-if="viewMode === 1" />
        </div>
      </AdminCard>
    </AdminPage>

    <AdminDialog v-if="showRowsConfirm" danger :title="$t('editview.to_rows_title')" icon="bi bi-list-ul"
      @close="showRowsConfirm = false">
      <p class="mb-0">{{ $t('editview.to_rows_text') }}</p>
      <template #footer>
        <button type="button" class="adm-btn" @click="showRowsConfirm = false">{{ $t('global.cancel') }}</button>
        <button type="button" class="adm-btn is-danger" @click="confirmRowsMode">
          {{ $t('editview.to_rows_confirm') }}
        </button>
      </template>
    </AdminDialog>

    <AdminDialog v-if="showJsonModal" title="JSON" :subtitle="viewInfo?.name" icon="bi bi-code-slash" size="lg"
      @close="showJsonModal = false">
      <textarea readonly :value="jsonEdit" rows="16" class="form-control json-modal" spellcheck="false"></textarea>
      <template #footer>
        <button type="button" class="adm-btn" @click="copyJson">
          <i :class="jsonCopied ? 'bi bi-check2' : 'bi bi-clipboard'" aria-hidden="true"></i>
          {{ jsonCopied ? $t('global.copied') : $t('global.copy') }}
        </button>
        <button type="button" class="adm-btn is-primary" @click="showJsonModal = false">{{ $t('global.close') }}</button>
      </template>
    </AdminDialog>
  </section>
</template>
