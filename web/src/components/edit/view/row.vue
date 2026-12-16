<script setup>
import { inject, onMounted } from "vue";
import { gridToRows } from '@/utils/viewLayout.js';

const parameters = inject('parameters');
const availableItems = inject('availableItems');

const COLUMNS = 12;

const rowUsage = (row) => row.reduce((total, item) => total + (Number(item.size) || 0), 0);
const rowFree = (row) => Math.max(0, COLUMNS - rowUsage(row));

// Tailles proposées pour un objet : ce qu'il occupe déjà plus la place libre.
const sizeChoices = (row, item) => Math.max(1, rowFree(row) + (Number(item.size) || 0));

function addRow() {
  parameters.value.items.push([]);
  addItem(parameters.value.items.length - 1);
}

function removeRow(rowIndex) {
  parameters.value.items.splice(rowIndex, 1);
}

function moveRow(rowIndex, delta) {
  const rows = parameters.value.items;
  const target = rowIndex + delta;
  if (target < 0 || target >= rows.length) return;
  rows.splice(target, 0, rows.splice(rowIndex, 1)[0]);
}

function addItem(rowIndex) {
  const row = parameters.value.items[rowIndex];
  row.push({
    title: null,
    size: Math.min(4, rowFree(row)),
    itemid: availableItems.value[0]?.id ?? null
  });
}

function removeItem(rowIndex, itemIndex) {
  const row = parameters.value.items[rowIndex];
  row.splice(itemIndex, 1);
  if (row.length === 0) {
    removeRow(rowIndex);
  }
}

function moveItem(rowIndex, itemIndex, delta) {
  const row = parameters.value.items[rowIndex];
  const target = itemIndex + delta;
  if (target < 0 || target >= row.length) return;
  row.splice(target, 0, row.splice(itemIndex, 1)[0]);
}

onMounted(() => {
  if (parameters.value?.version === 2) {
    parameters.value = gridToRows(parameters.value);
  }
});

// Redimensionnement à la souris par le bord droit d'un objet.
let resizing = null;

function startResize(event, rowIndex, itemIndex) {
  const track = event.currentTarget.closest('.vrow-track');
  resizing = {
    rowIndex,
    itemIndex,
    startX: event.clientX,
    initialSize: parameters.value.items[rowIndex][itemIndex].size,
    trackWidth: track?.offsetWidth || 1
  };

  document.body.style.userSelect = "none";
  document.body.style.cursor = "ew-resize";
  document.addEventListener('mousemove', handleResize);
  document.addEventListener('mouseup', stopResize);
}

function handleResize(event) {
  if (!resizing) return;

  const row = parameters.value.items[resizing.rowIndex];
  const item = row?.[resizing.itemIndex];
  if (!item) return;

  const max = rowFree(row) + item.size;
  const delta = Math.round(((event.clientX - resizing.startX) / resizing.trackWidth) * COLUMNS);
  item.size = Math.max(1, Math.min(max, resizing.initialSize + delta));
}

function stopResize() {
  resizing = null;
  document.body.style.userSelect = "";
  document.body.style.cursor = "";
  document.removeEventListener('mousemove', handleResize);
  document.removeEventListener('mouseup', stopResize);
}
</script>

<template>
  <div v-if="parameters && parameters.version === 1" class="vrow-mode">
    <div v-if="!parameters.items.length" class="adm-empty">
      <span class="adm-empty-icon"><i class="bi bi-list-ul" aria-hidden="true"></i></span>
      <p class="adm-empty-title">{{ $t('editview.empty_title') }}</p>
      <p class="adm-empty-text">{{ $t('editview.empty_rows') }}</p>
    </div>

    <section v-for="(row, rowIndex) in parameters.items" :key="rowIndex" class="vrow">
      <header class="vrow-head">
        <span class="vrow-index" aria-hidden="true">{{ rowIndex + 1 }}</span>
        <span class="vrow-name">{{ $t('editview.mode_row') }}</span>
        <span class="vrow-usage" :class="{ 'is-full': rowFree(row) === 0 }"
          :title="$t('editview.usage_hint')">{{ rowUsage(row) }} / {{ COLUMNS }}</span>
        <div class="vrow-actions">
          <button type="button" class="adm-action" :disabled="rowIndex === 0" :title="$t('editview.move_up')"
            :aria-label="$t('editview.move_up')" @click="moveRow(rowIndex, -1)">
            <i class="bi bi-arrow-up" aria-hidden="true"></i>
          </button>
          <button type="button" class="adm-action" :disabled="rowIndex === parameters.items.length - 1"
            :title="$t('editview.move_down')" :aria-label="$t('editview.move_down')" @click="moveRow(rowIndex, 1)">
            <i class="bi bi-arrow-down" aria-hidden="true"></i>
          </button>
          <button type="button" class="adm-action is-danger" :title="$t('editview.removerow')"
            :aria-label="$t('editview.removerow')" @click="removeRow(rowIndex)">
            <i class="bi bi-trash3" aria-hidden="true"></i>
          </button>
        </div>
      </header>

      <div class="vrow-track">
        <article v-for="(item, itemIndex) in row" :key="itemIndex" class="vcell"
          :class="{ 'is-unset': item.itemid === null || item.itemid === undefined }"
          :style="{ gridColumn: `span ${item.size}` }">
          <div class="vcell-head">
            <input :id="`title_${rowIndex}_${itemIndex}`" v-model="item.title" type="text" class="vcell-title"
              :placeholder="$t('editview.title_placeholder')" :aria-label="$t('editview.header_item')"
              autocomplete="off">
            <div class="vcell-actions">
              <button type="button" class="adm-action vcell-move" :disabled="itemIndex === 0"
                :title="$t('editview.move_left')" :aria-label="$t('editview.move_left')"
                @click="moveItem(rowIndex, itemIndex, -1)">
                <i class="bi bi-arrow-left" aria-hidden="true"></i>
              </button>
              <button type="button" class="adm-action vcell-move" :disabled="itemIndex === row.length - 1"
                :title="$t('editview.move_right')" :aria-label="$t('editview.move_right')"
                @click="moveItem(rowIndex, itemIndex, 1)">
                <i class="bi bi-arrow-right" aria-hidden="true"></i>
              </button>
              <button type="button" class="adm-action is-danger" :title="$t('editview.removeitem')"
                :aria-label="$t('editview.removeitem')" @click="removeItem(rowIndex, itemIndex)">
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </div>
          </div>

          <div class="vcell-body">
            <div class="vcell-object">
              <select v-model="item.itemid" class="adm-input" :aria-label="$t('editview.item')">
                <option :value="null" disabled>{{ $t('editview.choose_item') }}</option>
                <option v-for="object in availableItems" :key="object.id" :value="object.id">
                  #{{ object.id }} : {{ object.name }}
                </option>
              </select>
              <RouterLink v-if="item.itemid !== null && item.itemid !== undefined" class="adm-action"
                :to="{ name: 'edititem', params: { itemid: item.itemid } }" target="_blank"
                :title="$t('editview.open_item')" :aria-label="$t('editview.open_item')">
                <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>
              </RouterLink>
            </div>
            <label class="vcell-size">
              <span>{{ $t('editview.size') }}</span>
              <select v-model="item.size" class="adm-input">
                <option v-for="size in sizeChoices(row, item)" :key="size" :value="size">{{ size }} / {{ COLUMNS }}</option>
              </select>
            </label>
          </div>

          <div class="vcell-resize" :title="$t('editview.resize_hint')" @mousedown.prevent="startResize($event, rowIndex, itemIndex)">
            <span class="vcell-resize-grip"><i class="bi bi-grip-vertical" aria-hidden="true"></i></span>
          </div>
        </article>

        <button v-if="rowFree(row) > 0" type="button" class="vcell-add" :style="{ gridColumn: `span ${rowFree(row)}` }"
          @click="addItem(rowIndex)">
          <i class="bi bi-plus-lg" aria-hidden="true"></i>
          <span>{{ $t('editview.additem') }}</span>
        </button>
      </div>
    </section>

    <button type="button" class="adm-btn is-soft vrow-add" @click="addRow">
      <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ $t('editview.addrow') }}
    </button>
  </div>
</template>

<style scoped>
.vrow-mode {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

/* Chaque rangée est une bande teintée, repérée par un liseré et un numéro. */
.vrow {
  padding: 0.75rem 0.85rem 0.85rem;
  border: 1px solid rgba(245, 158, 11, 0.28);
  border-left: 4px solid rgb(245, 158, 11);
  border-radius: 0.9rem;
  background: rgba(245, 158, 11, 0.06);
}

.vrow-head {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  margin-bottom: 0.65rem;
}

.vrow-index {
  display: inline-grid;
  place-items: center;
  width: 1.7rem;
  height: 1.7rem;
  border-radius: 0.5rem;
  background: rgb(245, 158, 11);
  color: #1f1300;
  font-size: 0.85rem;
  font-weight: 800;
}

.vrow-name {
  color: var(--adm-ink);
  font-size: 0.9rem;
  font-weight: 700;
}

.vrow-usage {
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  background: var(--adm-fill);
  color: var(--adm-soft);
  font-size: 0.75rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.vrow-usage.is-full {
  background: rgba(16, 185, 129, 0.14);
  color: rgb(16, 185, 129);
}

.vrow-actions {
  display: flex;
  gap: 0.3rem;
  margin-left: auto;
}

.vrow-actions .adm-action,
.vcell-actions .adm-action,
.vcell-object .adm-action {
  width: 1.9rem;
  height: 1.9rem;
  font-size: 0.8rem;
}

.adm-action:disabled {
  opacity: 0.35;
  pointer-events: none;
}

.vrow-track {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 0.6rem;
}

.vcell {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--adm-line);
  border-radius: 0.8rem;
  background: var(--bs-body-bg);
  container-type: inline-size;
  transition: border-color 0.15s ease;
}

.vcell:hover,
.vcell:focus-within {
  border-color: rgba(245, 158, 11, 0.55);
}

.vcell.is-unset {
  border-style: dashed;
  border-color: rgba(245, 158, 11, 0.7);
}

.vcell-head {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.4rem 0.45rem 0.4rem 0.7rem;
  border-bottom: 1px solid var(--adm-line);
}

.vcell-title {
  flex: 1 1 auto;
  min-width: 0;
  padding: 0.15rem 0;
  border: 0;
  background: transparent;
  color: var(--adm-ink);
  font-size: 0.9rem;
  font-weight: 700;
  outline: none;
}

.vcell-title::placeholder {
  color: var(--adm-soft);
  font-weight: 500;
  opacity: 0.75;
}

.vcell-actions {
  display: flex;
  flex: 0 0 auto;
  gap: 0.25rem;
}

.vcell-body {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  padding: 0.6rem 0.7rem;
}

.vcell-object {
  display: flex;
  flex: 1 1 12rem;
  gap: 0.35rem;
  min-width: 0;
}

.vcell-object .adm-input {
  flex: 1 1 auto;
  min-width: 0;
}

.vcell-object .adm-action {
  flex: 0 0 auto;
  align-self: center;
}

.vcell-size {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 0.4rem;
  margin: 0;
  color: var(--adm-soft);
  font-size: 0.75rem;
  font-weight: 600;
}

.vcell-size .adm-input {
  width: auto;
}

/* Objets étroits : on garde l'essentiel. */
@container (max-width: 13rem) {
  .vcell-move,
  .vcell-size span {
    display: none;
  }

  .vcell-size,
  .vcell-size .adm-input {
    flex: 1 1 auto;
    width: 100%;
  }
}

@container (max-width: 8rem) {
  .vcell-object .adm-action {
    display: none;
  }

  .vcell-body {
    padding: 0.45rem;
  }

  .vcell-body .adm-input {
    padding-left: 0.4rem;
    font-size: 0.78rem;
  }
}

/* Poignée de largeur : une pastille à cheval sur le bord droit de l'objet. */
.vcell-resize {
  position: absolute;
  top: 0;
  right: -0.6rem;
  bottom: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.2rem;
  cursor: ew-resize;
}

.vcell-resize-grip {
  display: grid;
  place-items: center;
  width: 0.9rem;
  height: 2.4rem;
  border: 1px solid rgba(245, 158, 11, 0.75);
  border-radius: 999px;
  background: var(--bs-body-bg);
  color: rgb(245, 158, 11);
  font-size: 0.8rem;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.25);
  transition: height 0.15s ease, background-color 0.15s ease, color 0.15s ease;
}

.vcell-resize:hover .vcell-resize-grip,
.vcell-resize:active .vcell-resize-grip {
  height: 70%;
  background: rgb(245, 158, 11);
  color: #1f1300;
}

/* La place libre de la rangée, à la bonne largeur. */
.vcell-add {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  min-width: 0;
  min-height: 5.5rem;
  padding: 0.5rem;
  border: 1px dashed var(--adm-line);
  border-radius: 0.8rem;
  background: transparent;
  color: var(--adm-soft);
  font-size: 0.82rem;
  font-weight: 600;
  overflow: hidden;
  transition: border-color 0.15s ease, color 0.15s ease, background-color 0.15s ease;
}

.vcell-add:hover {
  border-color: rgba(245, 158, 11, 0.7);
  background: rgba(245, 158, 11, 0.08);
  color: rgb(245, 158, 11);
}

.vrow-add {
  align-self: flex-start;
}
</style>
