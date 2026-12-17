<script setup>
import { computed, ref, inject, watch, onMounted, onBeforeUnmount, nextTick, provide } from "vue";
import { useRoute, useRouter } from 'vue-router';
import axios from 'axios';

import HtmlEditor from "./item/HtmlEditor.vue";
import JSEditor from "./item/JavascriptEditor.vue";
import VisualTemplateEditor from "./item/VisualTemplateEditor.vue";
import TemplatePickerModal from "./item/TemplatePickerModal.vue";
import HelpDrawer from "./common/HelpDrawer.vue";
import sources from "./common/sources.vue";
import AdminPage from '@/components/admin/ui/AdminPage.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import EditTitle from './common/EditTitle.vue';
import EditSaveBar from './common/EditSaveBar.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import AdminDialog from '@/components/admin/ui/AdminDialog.vue';
import Preview from '../view/preview.vue';
import { compileTemplateDefinition, templateCatalog } from '@/templates/catalog.js';
import {
  extractGetVariableNames,
  formatGetQuery,
  mergeGetVariableDefaults,
  parseGetQuery
} from '@/utils/getVariables.js';
import {
  createVisualItemParameters,
  parseItemParameters,
  serializeVisualItemParameters,
  FREE_ITEM_MODE,
  VISUAL_ITEM_MODE
} from '@/utils/itemTemplate.js';

import { carryTemplateConfig, isTemplateConfigCustomized } from '@/utils/templateConfig.js';

const props = defineProps({
  itemid: [String, Number]
});

const typeSource = "item";

const route = useRoute();
const router = useRouter();
const goBack = () => router.push({ name: 'edit', query: { tab: 'items' } });
// Fichier affiché par l'éditeur en mode libre : 'html' ou 'js'.
const CODE_TAB_KEY = 'datalchemist.edititem.codeTab';
const storedCodeTab = localStorage.getItem(CODE_TAB_KEY);
// 'html', 'js', ou 'both' pour les deux côte à côte.
const codeTab = ref(['html', 'js', 'both'].includes(storedCodeTab) ? storedCodeTab : 'html');
const itemid = props.itemid || route.params.itemid;
const save = inject('save');
const apiUrl = inject('apiUrl');
save.value.safe();
const parameter = inject('parameters');
const i18n = inject('i18n');

const ItemInfo = ref(null);
const initialState = ref({
  name: '',
  template: '',
  javascript: '',
  parameters: ''
});

const isLoading = ref(false);
const loadError = ref('');
const previewModalBodyClass = 'item-preview-modal-open';

// Preview modal
const showPreview = ref(false);
const showTemplatePicker = ref(false);
const showHelp = ref(false);
// Dernier éditeur de code utilisé (0 : HTML, 1 : JavaScript), pour savoir où
// insérer un extrait de l'aide quand les deux sont affichés.
const lastEditor = ref(0);

function insertSnippet({ text, kind }) {
  const editors = [...document.querySelectorAll('.admin-edit-item-editor-wrap .CodeMirror')].map((el) => el.CodeMirror);
  let index = lastEditor.value;
  if (codeTab.value === 'html') index = 0;
  else if (codeTab.value === 'js') index = 1;
  else if (kind === 'js') index = 1;
  else if (kind === 'html') index = 0;

  const editor = editors[index];
  if (!editor) return;
  editor.replaceSelection(text);
  editor.focus();
}
const showConvertConfirmModal = ref(false);
const previewQueryInput = ref('');
const previewQueryParams = ref({});
const previewReloadToken = ref(0);
const previewLoadTime = ref(null);
const sourceListVersion = ref(0);
const previewSourceConfigs = ref([]);

function normalizePreviewQuery(params = {}) {
  return mergeGetVariableDefaults(
    detectedGetVariables.value,
    {
      ...sourceGetDefaults.value,
      ...params
    }
  );
}

function applyPreviewQueryFromInput() {
  previewQueryParams.value = normalizePreviewQuery(parseGetQuery(previewQueryInput.value));
  previewQueryInput.value = formatGetQuery(previewQueryParams.value);
}

async function loadPreviewSourceConfigs() {
  if (!itemid) return;

  try {
    const sourcesRes = await axios.get(`${apiUrl}/item/sources/${itemid}`);
    const linkedSources = sourcesRes.data || [];
    const details = await Promise.all(linkedSources.map(async (source) => {
      try {
        const res = await axios.get(`${apiUrl}/source/${source.id}`);
        return res.data?.json ? JSON.parse(res.data.json) : null;
      } catch {
        return null;
      }
    }));
    previewSourceConfigs.value = details.filter(Boolean);
  } catch (error) {
    previewSourceConfigs.value = [];
    console.error('Unable to load linked source configs for preview', error);
  }
}

async function openPreview() {
  await loadPreviewSourceConfigs();
  previewQueryParams.value = normalizePreviewQuery();
  previewQueryInput.value = formatGetQuery(previewQueryParams.value);
  previewLoadTime.value = null;
  previewReloadToken.value += 1;
  showPreview.value = true;
}

function closePreview() { showPreview.value = false; }
function closeTemplatePicker() { showTemplatePicker.value = false; }

function handleSourceChange() {
  sourceListVersion.value += 1;
  previewSourceConfigs.value = [];
  loadPreviewSourceConfigs();
}

function reloadPreview() {
  applyPreviewQueryFromInput();
  previewLoadTime.value = null;
  previewReloadToken.value += 1;
}

function handlePreviewKeydown(event) {
  if (event.key !== 'Escape') return;
  if (showPreview.value) closePreview();
  if (showTemplatePicker.value) closeTemplatePicker();
  if (showConvertConfirmModal.value) showConvertConfirmModal.value = false;
  if (pendingTemplateKey.value) pendingTemplateKey.value = '';
}
const code = ref("<!-- HTML Code -->");
const codeJs = ref("// Javascript Code");
const rawParameters = ref('');
const editorMode = ref(FREE_ITEM_MODE);
const visualTemplateMeta = ref(createVisualItemParameters());

provide('codeHtml', code);
provide('codeJs', codeJs);

const previewItem = computed(() => ({
  id: ItemInfo.value?.id,
  name: ItemInfo.value?.name,
  template: effectiveTemplate.value,
  javascript: effectiveJavascript.value,
  parameters: parametersForSave.value
}));

const parametersForSave = computed(() => editorMode.value === VISUAL_ITEM_MODE
  ? serializeVisualItemParameters(visualTemplateMeta.value)
  : rawParameters.value);
const sourceGetDefaults = computed(() => previewSourceConfigs.value.reduce((defaults, sourceConfig) => ({
  ...defaults,
  ...(sourceConfig?.getDefaults || {})
}), {}));
const detectedGetVariables = computed(() => {
  const names = new Set([
    ...extractGetVariableNames(effectiveTemplate.value),
    ...extractGetVariableNames(effectiveJavascript.value),
    ...extractGetVariableNames(parametersForSave.value)
  ]);

  previewSourceConfigs.value.forEach((sourceConfig) => {
    extractGetVariableNames(sourceConfig).forEach((name) => names.add(name));
  });

  return Array.from(names).sort((a, b) => a.localeCompare(b));
});

const previewQuerySignature = computed(() => JSON.stringify(previewQueryParams.value || {}));
const previewRenderKey = computed(() => `${previewReloadToken.value}:${previewQuerySignature.value}`);
const selectedVisualTemplate = computed(() => templateCatalog.find((template) => (
  template.key === visualTemplateMeta.value?.templateKey &&
  template.major === Number(visualTemplateMeta.value?.templateMajor)
)) || null);
const compiledVisualTemplate = computed(() => (
  editorMode.value === VISUAL_ITEM_MODE
    ? compileTemplateDefinition(selectedVisualTemplate.value, visualTemplateMeta.value?.config || {}, { item: ItemInfo.value })
    : null
));
const effectiveTemplate = computed(() => (
  editorMode.value === VISUAL_ITEM_MODE
    ? compiledVisualTemplate.value?.template || ''
    : code.value
));
const effectiveJavascript = computed(() => (
  editorMode.value === VISUAL_ITEM_MODE
    ? compiledVisualTemplate.value?.javascript || ''
    : codeJs.value
));
const visualTemplateHelpSections = computed(() => {
  const sections = selectedVisualTemplate.value?.helpSections || [];
  return [...new Set(['variables', ...sections, 'icons', 'bootstrap'])];
});

function switchEditorMode(mode) {
  if (mode === VISUAL_ITEM_MODE) {
    return;
  }

  if (mode === FREE_ITEM_MODE && editorMode.value === VISUAL_ITEM_MODE) {
    showConvertConfirmModal.value = true;
  }
}

function confirmFreeMode() {
  const compiled = compiledVisualTemplate.value;
  code.value = compiled?.template || code.value;
  codeJs.value = compiled?.javascript || codeJs.value;
  rawParameters.value = '';

  editorMode.value = FREE_ITEM_MODE;
  refreshSaveStatus();
  nextTick(refreshCodeMirror);
  showConvertConfirmModal.value = false;
}

// Changer de template repart d'une configuration neuve : on reprend ce qui
// existe dans les deux templates et on prévient avant de perdre le reste.
const pendingTemplateKey = ref('');
const pendingTemplate = computed(() => templateCatalog.find((entry) => entry.key === pendingTemplateKey.value) || null);

function applyVisualTemplate(template) {
  visualTemplateMeta.value = {
    ...createVisualItemParameters(template),
    config: carryTemplateConfig(selectedVisualTemplate.value, visualTemplateMeta.value?.config, template)
  };
  refreshSaveStatus();
}

function selectVisualTemplate(key) {
  const template = templateCatalog.find((entry) => entry.key === key);
  if (!template || template.key === selectedVisualTemplate.value?.key) {
    return;
  }

  if (isTemplateConfigCustomized(selectedVisualTemplate.value, visualTemplateMeta.value?.config)) {
    pendingTemplateKey.value = template.key;
    return;
  }

  applyVisualTemplate(template);
}

function confirmTemplateChange() {
  if (pendingTemplate.value) {
    applyVisualTemplate(pendingTemplate.value);
  }
  pendingTemplateKey.value = '';
}

const hasPendingChanges = computed(() => {
  if (!ItemInfo.value) {
    return false;
  }

  return (
    ItemInfo.value.name !== initialState.value.name ||
    effectiveTemplate.value !== initialState.value.template ||
    effectiveJavascript.value !== initialState.value.javascript ||
    parametersForSave.value !== initialState.value.parameters
  );
});

function refreshSaveStatus() {
  if (!ItemInfo.value) {
    return;
  }

  if (hasPendingChanges.value) {
    save.value.status.saveable()
  } else {
    save.value.status.show()
  }
}

function updateItemName(value) {
  if (!ItemInfo.value) {
    return;
  }

  ItemInfo.value.name = value;
  refreshSaveStatus();
}

function updateVisualTemplateMeta(templateMeta) {
  visualTemplateMeta.value = templateMeta;
  refreshSaveStatus();
}

const fetchItem = async () => {
  isLoading.value = true;
  loadError.value = '';

  try {
    const response = await axios.get(`${apiUrl}/item/${itemid}`);
    const data = response.data || {};

    code.value = data.template || '';
    codeJs.value = data.javascript || '';
    rawParameters.value = data.parameters || '';
    const parsedParameters = parseItemParameters(rawParameters.value);
    editorMode.value = parsedParameters.mode;
    visualTemplateMeta.value = parsedParameters.mode === VISUAL_ITEM_MODE
      ? parsedParameters
      : createVisualItemParameters();
    ItemInfo.value = data;
    initialState.value = {
      name: data.name || '',
      template: data.template || '',
      javascript: data.javascript || '',
      parameters: data.parameters || ''
    };
  } catch (error) {
    loadError.value = error.response?.data?.message || `Error fetching data for item ${itemid}`;
    console.error(`Error fetching data for item ${itemid}`, error);
  } finally {
    isLoading.value = false;
  }
};

/**
 * Updates an item on the server by sending a POST request to the '/item' endpoint.
 *
 * @return {Promise} A Promise that resolves with the server response or rejects with an error.
 */
function updateItem() {
  if (!ItemInfo.value) {
    return;
  }

  axios.post(`${apiUrl}/item`, {
    id: ItemInfo.value.id,
    name: ItemInfo.value.name,
    template: effectiveTemplate.value,
    javascript: effectiveJavascript.value,
    parameters: parametersForSave.value
  })
    .then(function () {
      rawParameters.value = parametersForSave.value;
      initialState.value = {
        name: ItemInfo.value.name || '',
        template: effectiveTemplate.value,
        javascript: effectiveJavascript.value,
        parameters: parametersForSave.value
      };
      save.value.status.show()
    })
    .catch(function (error) {
      console.log(error);
      save.value.status.error()
    });
}

watch(hasPendingChanges, () => refreshSaveStatus());

const refreshCodeMirror = () => {
  document.querySelectorAll('.CodeMirror').forEach((el) => {
    el.CodeMirror.refresh();
  });
};

// Un éditeur masqué (v-show) se redessine quand il redevient visible.
watch(codeTab, (tab) => {
  localStorage.setItem(CODE_TAB_KEY, tab);
  nextTick(refreshCodeMirror);
});

watch([showPreview, showTemplatePicker, showConvertConfirmModal], ([isPreviewOpen, isTemplatePickerOpen, isConvertConfirmOpen]) => {
  document.body.classList.toggle(previewModalBodyClass, isPreviewOpen || isTemplatePickerOpen || isConvertConfirmOpen);
});

onMounted(async () => {
  await fetchItem();
  await loadPreviewSourceConfigs();
  save.value.function = updateItem
  save.value.status.show()
  window.addEventListener('keydown', handlePreviewKeydown);
  refreshCodeMirror();
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handlePreviewKeydown);
  document.body.classList.remove(previewModalBodyClass);
});
</script>

<template>
  <section class="adm adm-scope is-single is-wide admin-edit-item-page">
    <AdminPage compact :title="ItemInfo?.name || $t('edititem.header')" :subtitle="$t('edititem.subtitle')"
      icon="bi bi-box-seam-fill" color="59, 130, 246" :back="$t('menu.edit')" @back="goBack">
      <template v-if="ItemInfo" #title>
        <EditTitle :model-value="ItemInfo.name" @update:model-value="updateItemName" />
      </template>
      <template v-if="ItemInfo" #side>
        <span class="adm-pill" :style="{ '--adm-c': TONES.off }">ID {{ ItemInfo.id }}</span>
        <span class="adm-pill">
          {{ editorMode === VISUAL_ITEM_MODE ? $t('edit.item_modes.visual') : $t('edit.item_modes.free') }}
        </span>
        <EditSaveBar part="state" :dirty="hasPendingChanges" />
        <EditSaveBar :dirty="hasPendingChanges" />
      </template>

      <div v-if="isLoading" class="adm-skeleton" role="status" :aria-label="$t('edititem.loading')"></div>

      <div v-else-if="loadError" class="adm-banner is-danger" role="alert">
        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
        <div class="flex-grow-1">
          <strong>{{ $t('edititem.loaderror') }}</strong>
          <div>{{ loadError }}</div>
        </div>
        <button type="button" class="adm-btn" @click="fetchItem">
          <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ $t('edititem.retry') }}
        </button>
      </div>

      <div v-else class="adm-grid is-editor">
        <div class="adm-stack">
          <VisualTemplateEditor v-if="editorMode === VISUAL_ITEM_MODE" :template-meta="visualTemplateMeta"
            :item-id="itemid" :source-list-version="sourceListVersion"
            @update:template-meta="updateVisualTemplateMeta">
            <template #tools>
              <button type="button" class="adm-btn is-soft" :aria-pressed="showHelp" :title="$t('edit.help.hint')" @click="showHelp = !showHelp">
                <i class="bi bi-life-preserver" aria-hidden="true"></i>{{ $t('edit.help.open') }}
              </button>
              <button type="button" class="adm-btn is-primary" :title="$t('edititem.preview_local_hint')" @click="openPreview">
                <i class="bi bi-eye-fill" aria-hidden="true"></i>{{ $t('edititem.preview') }}
              </button>
            </template>
          </VisualTemplateEditor>

          <AdminCard v-else flush class="admin-edit-item-editor-panel">
            <template #tools>
              <div class="adm-filters" role="tablist">
                <button type="button" role="tab" :class="{ 'is-active': codeTab === 'html' }"
                  :aria-selected="codeTab === 'html'" @click="codeTab = 'html'">
                  <i class="bi bi-filetype-html" aria-hidden="true"></i>template.html
                </button>
                <button type="button" role="tab" :class="{ 'is-active': codeTab === 'js' }"
                  :aria-selected="codeTab === 'js'" @click="codeTab = 'js'">
                  <i class="bi bi-filetype-js" aria-hidden="true"></i>script.js
                </button>
                <button type="button" role="tab" class="admin-edit-item-split-tab" :class="{ 'is-active': codeTab === 'both' }"
                  :aria-selected="codeTab === 'both'" :title="$t('edititem.split_hint')" @click="codeTab = 'both'">
                  <i class="bi bi-layout-split" aria-hidden="true"></i>{{ $t('edititem.split') }}
                </button>
              </div>
              <div class="adm-toolbar-end">
                <button type="button" class="adm-btn is-soft" :aria-pressed="showHelp" :title="$t('edit.help.hint')" @click="showHelp = !showHelp">
                  <i class="bi bi-life-preserver" aria-hidden="true"></i>{{ $t('edit.help.open') }}
                </button>
                <button type="button" class="adm-btn is-primary" :title="$t('edititem.preview_local_hint')" @click="openPreview">
                  <i class="bi bi-eye-fill" aria-hidden="true"></i>{{ $t('edititem.preview') }}
                </button>
              </div>
            </template>

            <div v-if="parameter?.name" class="admin-edit-item-editor-stage" :class="{ 'is-split': codeTab === 'both' }">
              <div v-show="codeTab !== 'js'" class="admin-edit-item-editor-wrap" role="tabpanel" @focusin="lastEditor = 0">
                <HtmlEditor />
              </div>
              <div v-show="codeTab !== 'html'" class="admin-edit-item-editor-wrap" role="tabpanel" @focusin="lastEditor = 1">
                <JSEditor />
              </div>
            </div>
          </AdminCard>
        </div>

        <div class="adm-stack">
          <AdminCard v-if="editorMode === VISUAL_ITEM_MODE" :title="$t('edititem.templates.selected')">
            <template #tools>
              <span class="adm-pill" :style="{ '--adm-c': TONES.off }">v{{ selectedVisualTemplate?.major || '-' }}</span>
            </template>
            <strong class="adm-identity-name">{{ selectedVisualTemplate?.name || '-' }}</strong>
            <template #foot>
              <button type="button" class="adm-btn is-danger" @click="switchEditorMode(FREE_ITEM_MODE)">
                <i class="bi bi-code-slash" aria-hidden="true"></i>{{ $t('edititem.templates.convert_to_free') }}
              </button>
              <button type="button" class="adm-btn" @click="showTemplatePicker = true">
                <i class="bi bi-arrow-repeat" aria-hidden="true"></i>{{ $t('edititem.templates.change') }}
              </button>
            </template>
          </AdminCard>

          <sources :typeSource="typeSource" :parentId="itemid" :can-insert="editorMode === FREE_ITEM_MODE"
            @source-change="handleSourceChange" @insert="insertSnippet" />
        </div>
      </div>
    </AdminPage>

    <AdminDialog v-if="showConvertConfirmModal" danger icon="bi bi-exclamation-triangle-fill"
      :title="$t('edititem.templates.convert_to_free')" @close="showConvertConfirmModal = false">
      <p class="mb-0">{{ $t('edititem.templates.convert_confirm') }}</p>
      <template #footer>
        <button type="button" class="adm-btn" @click="showConvertConfirmModal = false">{{ $t('global.cancel') }}</button>
        <button type="button" class="adm-btn is-danger" @click="confirmFreeMode">
          {{ $t('edititem.templates.convert_to_free') }}
        </button>
      </template>
    </AdminDialog>

    <AdminDialog v-if="pendingTemplate" icon="bi bi-arrow-repeat" :title="$t('edititem.templates.change_title')"
      :subtitle="pendingTemplate.name" @close="pendingTemplateKey = ''">
      <p class="mb-0">{{ $t('edititem.templates.change_text') }}</p>
      <template #footer>
        <button type="button" class="adm-btn" @click="pendingTemplateKey = ''">{{ $t('global.cancel') }}</button>
        <button type="button" class="adm-btn is-primary" @click="confirmTemplateChange">
          {{ $t('edititem.templates.change') }}
        </button>
      </template>
    </AdminDialog>
  </section>

  <!-- Modal Preview -->
  <div class="modal fade adm-scope admin-edit-item-preview-modal" tabindex="-1" role="dialog" aria-modal="true"
    :aria-hidden="!showPreview" aria-labelledby="item-preview-modal-title" :class="{ show: showPreview }"
    :style="{ display: showPreview ? 'block' : 'none' }" @click.self="closePreview">
    <div class="modal-dialog modal-xl modal-dialog-scrollable modal-dialog-centered admin-edit-item-preview-dialog">
      <div class="modal-content admin-edit-item-preview-content">
        <div class="modal-header admin-edit-item-preview-header">
          <div class="admin-edit-item-preview-title-row">
            <span class="admin-edit-item-preview-badge" aria-hidden="true">
              <i class="bi bi-eye-fill"></i>
            </span>
            <h5 id="item-preview-modal-title" class="modal-title">
              {{ $t('edititem.preview') }}
              <span v-if="ItemInfo?.name" class="admin-edit-item-preview-item-name">- {{ ItemInfo.name }}</span>
              <span class="badge text-bg-info ms-2" v-if="previewLoadTime !== null">
                <i class="bi bi-stopwatch me-1"></i>{{ previewLoadTime }} ms
              </span>
            </h5>
          </div>

          <div class="admin-edit-item-preview-tools">
            <label for="preview-query-input" class="admin-edit-item-preview-query-label">{{
              $t('edititem.preview_query_label') }}</label>
            <div class="input-group input-group-sm admin-edit-item-preview-query-group">
              <span class="input-group-text" aria-hidden="true">?</span>
              <input id="preview-query-input" v-model="previewQueryInput" type="text" class="form-control"
                :placeholder="$t('edititem.preview_query_placeholder')" autocomplete="off" spellcheck="false"
                @keydown.enter.prevent="reloadPreview">
              <button type="button" class="btn btn-outline-secondary" @click="reloadPreview">
                <i class="bi bi-arrow-clockwise me-1"></i>{{ $t('edititem.preview_reload') }}
              </button>
            </div>
          </div>

          <button type="button" class="btn-close" @click="closePreview"></button>
        </div>

        <div class="modal-body admin-edit-item-preview-body">
          <div class="admin-edit-item-preview-canvas">
            <Preview v-if="showPreview && ItemInfo" :key="previewRenderKey" :itemid="itemid" :mode="'edit'"
              :item="previewItem" :preview-query="previewQueryParams" :refresh-token="previewReloadToken"
              @data-loaded="previewLoadTime = $event" />
          </div>
        </div>

        <div class="modal-footer admin-edit-item-preview-footer">
          <small class="text-secondary admin-edit-item-preview-footer-hint">{{ $t('edititem.preview_local_hint')
          }}</small>
          <button type="button" class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
            @click="closePreview">
            <span>{{ $t('global.close') }}</span>
            <kbd class="admin-edit-item-preview-esc">Esc</kbd>
          </button>
        </div>
      </div>
    </div>
  </div>

  <HelpDrawer v-model:open="showHelp" context="item"
    :sections="editorMode === VISUAL_ITEM_MODE ? visualTemplateHelpSections : null"
    :kind="editorMode === FREE_ITEM_MODE && codeTab !== 'both' ? codeTab : null"
    :can-insert="editorMode === FREE_ITEM_MODE" @insert="insertSnippet" />

  <TemplatePickerModal :open="showTemplatePicker" :selected-key="visualTemplateMeta.templateKey"
    @close="closeTemplatePicker" @select="selectVisualTemplate" />
</template>
