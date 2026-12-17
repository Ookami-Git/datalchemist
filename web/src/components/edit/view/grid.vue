<script setup>
import { onMounted, nextTick, watch, inject } from 'vue';
import { GridStack } from 'gridstack';
import 'gridstack/dist/gridstack.min.css';
import { rowsToGrid } from '@/utils/viewLayout.js';

const parameters = inject('parameters');
const availableItems = inject('availableItems');

let grid = null;

onMounted(async () => {
  if (parameters.value?.version === 1) {
    parameters.value = rowsToGrid(parameters.value);
  }

  await nextTick();
  grid = GridStack.init({
    float: parameters.value.float,
    cellHeight: '70px',
    column: 12,
    minRow: 1,
    margin: 10,
    disableOneColumnMode: false,
    columnOpts: {
      breakpoints: [
        { w: 480, c: 1 },
        { w: 768, c: 3 },
        { w: 992, c: 5 },
        { w: 1200, c: 12 }
      ]
    },
  });

  grid.on('change', onChange);
});

// Reporte dans la vue les déplacements et redimensionnements faits à la souris.
function onChange(event, changedNodes) {
  (changedNodes || []).forEach((node) => {
    const widget = parameters.value.items.find((w) => w.id === node.id);
    if (!widget) {
      console.warn('View grid: unknown widget', node.id);
      return;
    }
    widget.x = node.x;
    widget.y = node.y;
    widget.w = node.w;
    widget.h = node.h;
  });
}

function addWidget() {
  const items = parameters.value.items;
  const ids = items.map((w) => parseInt(w.id?.replace('w_', ''))).filter(Number.isFinite);
  const nextId = ids.length ? Math.max(...ids) + 1 : 0;
  // Posé sous les objets existants : rien ne bouge dans la mise en page.
  const bottom = items.reduce((max, w) => Math.max(max, (w.y || 0) + (w.h || 0)), 0);
  const node = {
    x: 0,
    y: bottom,
    w: 4,
    h: 4,
    id: 'w_' + nextId,
    title: '',
    itemid: null,
    autoResize: true,
  };
  items.push(node);
  nextTick(() => {
    grid.makeWidget(`#${node.id}`);
    const el = document.getElementById(node.id);
    el?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    el?.querySelector('select')?.focus({ preventScroll: true });
  });
}

function removeWidget(widget) {
  const index = parameters.value.items.findIndex((w) => w.id === widget.id);
  if (index < 0) return;
  grid.removeWidget(`#${widget.id}`, false);
  parameters.value.items.splice(index, 1);
}

watch(
  () => parameters.value.float,
  (float) => {
    if (grid) grid.float(Boolean(float));
  }
);
</script>

<template>
  <div v-if="parameters && parameters.version === 2" class="vgrid-mode">
    <div class="vgrid-bar">
      <button type="button" class="adm-btn is-soft" @click="addWidget">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ $t('editview.additem') }}
      </button>
      <label class="adm-switch" :title="$t('editview.float_help')">
        <input v-model="parameters.float" type="checkbox">
        <span class="adm-switch-track"></span>
        <span class="adm-switch-label">{{ $t('editview.float') }}</span>
      </label>
      <span class="vgrid-hint">{{ $t('editview.grid_hint') }}</span>
    </div>

    <div class="vgrid-canvas">
      <div v-if="!parameters.items.length" class="adm-empty vgrid-empty">
        <span class="adm-empty-icon"><i class="bi bi-grid-1x2" aria-hidden="true"></i></span>
        <p class="adm-empty-title">{{ $t('editview.empty_title') }}</p>
        <p class="adm-empty-text">{{ $t('editview.empty_grid') }}</p>
      </div>

      <div class="grid-stack">
        <div v-for="w in parameters.items" :id="w.id" :key="w.id" class="grid-stack-item" :gs-x="w.x" :gs-y="w.y"
          :gs-w="w.w" :gs-h="w.h" :gs-id="w.id">
          <div class="grid-stack-item-content vwidget"
            :class="{ 'is-unset': w.itemid === null || w.itemid === undefined }">
            <div class="vwidget-head">
              <i class="bi bi-grip-vertical vwidget-grip" aria-hidden="true"></i>
              <input :id="`title_${w.id}`" v-model="w.title" type="text" class="vwidget-title"
                :placeholder="$t('editview.title_placeholder')" :aria-label="$t('editview.header_item')"
                autocomplete="off">
              <button type="button" class="adm-action" :class="{ 'is-on': w.autoResize }" :aria-pressed="!!w.autoResize"
                :title="`${$t('editview.resize')} : ${w.autoResize ? $t('global.yes') : $t('global.no')}`"
                :aria-label="$t('editview.resize')" @click="w.autoResize = !w.autoResize">
                <i class="bi bi-arrows-angle-expand" aria-hidden="true"></i>
              </button>
              <button type="button" class="adm-action is-danger" :title="$t('editview.removeitem')"
                :aria-label="$t('editview.removeitem')" @click="removeWidget(w)">
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </div>
            <div class="vwidget-body">
              <select v-model="w.itemid" class="adm-input" :aria-label="$t('editview.item')">
                <option :value="null" disabled>{{ $t('editview.choose_item') }}</option>
                <option v-for="item in availableItems" :key="item.id" :value="item.id">
                  #{{ item.id }} : {{ item.name }}
                </option>
              </select>
              <RouterLink v-if="w.itemid !== null && w.itemid !== undefined" class="adm-action"
                :to="{ name: 'edititem', params: { itemid: w.itemid } }" target="_blank"
                :title="$t('editview.open_item')" :aria-label="$t('editview.open_item')">
                <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>
              </RouterLink>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.vgrid-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.75rem 1.25rem;
  margin-bottom: 0.9rem;
}

.vgrid-hint {
  margin-left: auto;
  color: var(--adm-soft);
  font-size: 0.82rem;
}

.vgrid-canvas {
  position: relative;
}

.vgrid-empty {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
}

:deep(.grid-stack) {
  min-height: 420px;
}

.vwidget {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--adm-line);
  border-radius: 0.8rem;
  background: var(--bs-body-bg);
  overflow: hidden;
  transition: border-color 0.15s ease;
}

.vwidget:hover,
.vwidget:focus-within {
  border-color: rgba(245, 158, 11, 0.55);
}

.vwidget.is-unset {
  border-style: dashed;
  border-color: rgba(245, 158, 11, 0.7);
}

.vwidget-head {
  display: flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.4rem 0.45rem 0.4rem 0.4rem;
  border-bottom: 1px solid var(--adm-line);
  cursor: move;
}

.vwidget-grip {
  flex: 0 0 auto;
  color: var(--adm-soft);
  opacity: 0.6;
}

.vwidget-title {
  flex: 1 1 auto;
  min-width: 0;
  padding: 0.15rem 0;
  border: 0;
  background: transparent;
  color: var(--adm-ink);
  font-size: 0.9rem;
  font-weight: 700;
  outline: none;
  cursor: text;
}

.vwidget-title::placeholder {
  color: var(--adm-soft);
  font-weight: 500;
  opacity: 0.75;
}

.vwidget .adm-action {
  flex: 0 0 auto;
  width: 1.9rem;
  height: 1.9rem;
  font-size: 0.8rem;
}

.vwidget .adm-action.is-on {
  border-color: rgba(245, 158, 11, 0.6);
  background: rgba(245, 158, 11, 0.16);
  color: rgb(245, 158, 11);
}

.vwidget-body {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.6rem 0.7rem;
}

.vwidget-body .adm-input {
  flex: 1 1 auto;
  min-width: 0;
}
</style>
