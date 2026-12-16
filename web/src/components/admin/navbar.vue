<script setup>
import { computed, inject, onMounted, ref, watch } from "vue";
import YAML from "yaml";
import axios from "axios";
import AdminPage from "./ui/AdminPage.vue";
import AdminCard from "./ui/AdminCard.vue";
import AdminIconPicker from "./ui/AdminIconPicker.vue";
import { SECTIONS } from "./ui/sections.js";
import { TONES } from "./ui/tones.js";

const apiUrl = inject("apiUrl");
const save = inject("save");
const i18n = inject("i18n");

const section = SECTIONS.navbar;
const parameter = inject("parameters");
const menuItems = ref([]);
const views = ref([]);
const loadError = ref("");
const initialized = ref(false);
// Menu tel qu'il est enregistré : sert à savoir s'il reste des modifications.
const savedMenu = ref("");
const selectedItem = ref(null);
const selectedParentItem = ref(null);

save.value.safe();

const resourceLinks = [
  { href: "https://icons.getbootstrap.com/", icon: "bi bi-bootstrap", labelKey: "admin.navbar.resources.bootstrapIcons" },
  { href: "https://fontawesome.com/search?o=r&m=free", icon: "fab fa-font-awesome", labelKey: "admin.navbar.resources.fontAwesome" },
];

const ENTRY_TYPES = [
  { id: "link", icon: "bi bi-link-45deg" },
  { id: "submenu", icon: "bi bi-diagram-2" },
  { id: "divider", icon: "bi bi-hr" },
];

function createItem() {
  return { name: "", link: "", icon: "" };
}

function cleanItem(item) {
  if (item.divider) return { divider: true };
  const clean = { name: String(item.name || "") };
  if (item.link && !item.subitems) clean.link = String(item.link);
  if (item.icon) clean.icon = String(item.icon);
  if (item.external) clean.external = true;
  if (item.newtab) clean.newtab = true;
  if (Array.isArray(item.subitems) && item.subitems.length) {
    clean.subitems = item.subitems.map(cleanItem);
  }
  return clean;
}


// Une entrée est incomplète s'il lui manque son libellé ou, pour un lien, sa
// destination.
function isIncomplete(item) {
  if (item.divider) return false;
  if (!String(item.name || "").trim()) return true;
  return !item.subitems && !String(item.link || "").trim();
}

const allEntries = computed(() => menuItems.value.flatMap((item) => [item, ...(item.subitems || [])]));
const entryCount = computed(() => allEntries.value.filter((item) => !item.divider).length);
const incompleteCount = computed(() => allEntries.value.filter(isIncomplete).length);
const dirty = computed(() => initialized.value && serializeMenu() !== savedMenu.value);

const statePill = computed(() => {
  if (incompleteCount.value > 0) {
    return { color: TONES.warn, icon: "bi bi-exclamation-circle-fill", labelKey: "admin.navbar.status.incomplete" };
  }
  if (dirty.value) {
    return { color: TONES.info, icon: "bi bi-pencil-fill", labelKey: "admin.navbar.status.valid" };
  }
  return { color: TONES.ok, icon: "bi bi-check-circle-fill", labelKey: "admin.navbar.status.saved" };
});

// Icône affichée dans le menu quand aucune n'est choisie : les mêmes replis
// que le vrai menu, un dossier pour un sous-menu (components/navbar/dropdown.vue)
// et un carré numéroté pour un lien (components/navbar/item.vue).
function menuIcon(item, index) {
  if (item.icon) return item.icon;
  if (item.subitems) return "bi bi-folder2-open";
  return `bi bi-${(index % 9) + 1}-square-fill`;
}

// Renommer sur place : la ligne devient l'entrée sélectionnée, et le
// glisser-déposer est suspendu pour laisser la souris sélectionner du texte.
const renaming = ref(false);

function startRename(item, parent = null) {
  renaming.value = true;
  if (selectedItem.value !== item) selectItem(item, parent);
}

// Infobulle d'une entrée : sa nature et sa destination.
function entryMeta(item) {
  if (item.divider) return i18n.global.t("admin.navbar.types.divider");
  if (item.subitems) return `${i18n.global.t("admin.navbar.types.submenu")} · ${item.subitems.length}`;
  if (!item.link) return i18n.global.t("admin.navbar.types.link");
  const view = views.value.find((candidate) => `/view/${candidate.id}` === item.link);
  return view ? view.name : item.link;
}

function loadMenu(value) {
  try {
    const parsed = value ? YAML.parse(value) : [];
    if (parsed !== null && !Array.isArray(parsed)) throw new Error("menu must be an array");
    menuItems.value = (parsed || []).map(cleanItem);
    loadError.value = "";
    // Sélectionner le premier élément s'il y en a un
    if (menuItems.value.length > 0) {
      selectItem(menuItems.value[0]);
    }
  } catch (error) {
    menuItems.value = [];
    loadError.value = error?.message || String(error);
  }
}

function selectItem(item, parentItem = null) {
  selectedItem.value = item;
  selectedParentItem.value = parentItem;
}

function addMenuItem(position = "end") {
  const item = createItem();
  if (position === "start") {
    menuItems.value.unshift(item);
  } else {
    menuItems.value.push(item);
  }
  selectItem(item);
}

function addSubMenuItem(parentItem) {
  if (!parentItem.subitems) parentItem.subitems = [];
  const subitem = createItem();
  parentItem.subitems.push(subitem);
  selectItem(subitem, parentItem);
}

function handleRemoveItem(items, index, parentItem = null) {
  const itemToRemove = items[index];
  if (selectedItem.value === itemToRemove) {
    selectedItem.value = null;
    selectedParentItem.value = null;
  }
  items.splice(index, 1);
}

function removeItem(items, index) {
  items.splice(index, 1);
}

// Drag & Drop
const draggingIndex = ref(null);
const draggingSubIndex = ref(null);
const draggingParentIndex = ref(null);
const dragOverIndex = ref(null);
const dragOverSubIndex = ref(null);
const dragOverParentIndex = ref(null);
const dragOverMainEnd = ref(false);

function clearDragState() {
  draggingIndex.value = null;
  draggingSubIndex.value = null;
  draggingParentIndex.value = null;
  dragOverIndex.value = null;
  dragOverSubIndex.value = null;
  dragOverParentIndex.value = null;
  dragOverMainEnd.value = false;
}

function onMainEndDrop(event) {
  if (draggingIndex.value !== null) {
    const item = menuItems.value.splice(draggingIndex.value, 1)[0];
    menuItems.value.push(item);
  } else if (draggingParentIndex.value !== null && draggingSubIndex.value !== null) {
    const sourceParent = menuItems.value[draggingParentIndex.value];
    const item = sourceParent.subitems.splice(draggingSubIndex.value, 1)[0];
    menuItems.value.push(item);
  }
  clearDragState();
}

function onDragStart(index, event) {
  clearDragState();
  draggingIndex.value = index;
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData("text/plain", index);
}

function onDragOver(index, event) {
  if (draggingIndex.value !== null && draggingIndex.value === index) return;
  event.preventDefault();
  dragOverIndex.value = index;
  dragOverSubIndex.value = null;
  dragOverParentIndex.value = null;
}

function onDragLeave(index, event) {
  if (dragOverIndex.value === index) {
    dragOverIndex.value = null;
  }
}

function onDrop(index, event) {
  if (draggingIndex.value !== null) {
    if (draggingIndex.value === index) return;
    const item = menuItems.value.splice(draggingIndex.value, 1)[0];
    menuItems.value.splice(index, 0, item);
  } else if (draggingParentIndex.value !== null && draggingSubIndex.value !== null) {
    const sourceParent = menuItems.value[draggingParentIndex.value];
    const item = sourceParent.subitems.splice(draggingSubIndex.value, 1)[0];
    menuItems.value.splice(index, 0, item);
  }
  clearDragState();
}

function onSubDragStart(parentIndex, subIndex, event) {
  clearDragState();
  draggingParentIndex.value = parentIndex;
  draggingSubIndex.value = subIndex;
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData("text/plain", `${parentIndex}-${subIndex}`);
}

function onSubDragOver(parentIndex, subIndex, event) {
  if (draggingIndex.value !== null) {
    const item = menuItems.value[draggingIndex.value];
    if (item && item.subitems) return;
  }
  if (draggingParentIndex.value === parentIndex && draggingSubIndex.value === subIndex) return;
  event.preventDefault();
  dragOverParentIndex.value = parentIndex;
  dragOverSubIndex.value = subIndex;
  dragOverIndex.value = null;
}

function onSubDragLeave(parentIndex, subIndex, event) {
  if (dragOverParentIndex.value === parentIndex && dragOverSubIndex.value === subIndex) {
    dragOverSubIndex.value = null;
  }
}

function onSubDrop(parentIndex, subIndex, event) {
  if (draggingParentIndex.value === parentIndex && draggingSubIndex.value === subIndex) return;

  if (draggingSubIndex.value !== null && draggingParentIndex.value !== null) {
    const sourceParent = menuItems.value[draggingParentIndex.value];
    const targetParent = menuItems.value[parentIndex];
    const item = sourceParent.subitems.splice(draggingSubIndex.value, 1)[0];
    targetParent.subitems.splice(subIndex, 0, item);
  } else if (draggingIndex.value !== null) {
    const item = menuItems.value[draggingIndex.value];
    if (item.subitems) return;
    const targetParent = menuItems.value[parentIndex];
    menuItems.value.splice(draggingIndex.value, 1);
    if (!targetParent.subitems) targetParent.subitems = [];
    targetParent.subitems.splice(subIndex, 0, item);
  }
  clearDragState();
}

function onSubListDragOver(parentIndex, event) {
  if (draggingIndex.value !== null) {
    const item = menuItems.value[draggingIndex.value];
    if (item && item.subitems) return;
  }
  event.preventDefault();
  dragOverParentIndex.value = parentIndex;
  dragOverSubIndex.value = -1;
  dragOverIndex.value = null;
}

function onSubListDragLeave(event) {
  if (dragOverSubIndex.value === -1) {
    dragOverSubIndex.value = null;
  }
}

function onSubListDrop(parentIndex, event) {
  const targetParent = menuItems.value[parentIndex];
  if (!targetParent || !targetParent.subitems) return;

  if (draggingSubIndex.value !== null && draggingParentIndex.value !== null) {
    if (draggingParentIndex.value === parentIndex) {
      const item = targetParent.subitems.splice(draggingSubIndex.value, 1)[0];
      targetParent.subitems.push(item);
    } else {
      const sourceParent = menuItems.value[draggingParentIndex.value];
      const item = sourceParent.subitems.splice(draggingSubIndex.value, 1)[0];
      targetParent.subitems.push(item);
    }
  } else if (draggingIndex.value !== null) {
    const item = menuItems.value[draggingIndex.value];
    if (item.subitems) return;
    menuItems.value.splice(draggingIndex.value, 1);
    targetParent.subitems.push(item);
  }
  clearDragState();
}

function itemType(item) {
  if (item.divider) return "divider";
  return item.subitems ? "submenu" : "link";
}

function setItemType(item, type) {
  if (type === "divider") {
    // Un séparateur n'a pas de sous-liens : on les retire, comme pour un lien.
    item.divider = true;
    delete item.subitems;
    return;
  }

  item.divider = false;
  if (type === "submenu") {
    if (!item.subitems) item.subitems = [createItem()];
    return;
  }
  delete item.subitems;
}

// Pour forcer la réactivité lors de la sélection de type pour un sous-élément
function setSubitemType(subitem, dividerVal) {
  subitem.divider = dividerVal;
}

function isKnownInternalView(link) {
  return views.value.some((view) => `/view/${view.id}` === link);
}

function changeInternalDestination(item, event) {
  const value = event.target.value;
  if (value === "__custom__") {
    item._customInternal = true;
    item.link = "";
    return;
  }
  item._customInternal = false;
  item.link = value;
}

function setExternal(item, external) {
  item.external = external;
  if (!external && !item.link) item.link = "";
}

function serializeMenu() {
  return YAML.stringify(menuItems.value.map(cleanItem));
}

function saveMenu() {
  axios.put(`${apiUrl}/parameter/menu`, {
    Name: "menu",
    Value: serializeMenu(),
  })
    .then(() => {
      parameter.value.menu = serializeMenu();
      savedMenu.value = serializeMenu();
      localStorage.setItem("reloadparameters", true);
      save.value.status.show();
    })
    .catch((error) => {
      console.log(error);
      save.value.status.error();
    });
}

watch(parameter, () => {
  if (!parameter?.value || initialized.value) return;
  loadMenu(parameter.value.menu || "");
  savedMenu.value = serializeMenu();
  initialized.value = true;
}, { deep: true, immediate: true });

watch(dirty, (isDirty) => {
  if (isDirty) {
    save.value.status.saveable();
  } else {
    save.value.status.show();
  }
});

onMounted(() => {
  save.value.function = saveMenu;
  save.value.status.show();
  axios.get(`${apiUrl}/views`)
    .then((response) => { views.value = response.data || []; })
    .catch((error) => console.error("Failed to fetch views", error));
});
</script>

<template>
  <AdminPage :title="$t('admin.navbar.header')" :subtitle="$t('admin.navbar.subtitle')" :icon="section.icon"
    :color="section.color">
    <template #side>
      <div class="adm-stat">
        <span class="adm-stat-value">{{ entryCount }}</span>
        <span class="adm-stat-label">{{ $t('admin.navbar.status.entries') }}</span>
      </div>
      <span class="adm-pill" :style="{ '--adm-c': statePill.color }">
        <i :class="statePill.icon" aria-hidden="true"></i>
        {{ $t(statePill.labelKey, { count: incompleteCount }) }}
      </span>
    </template>

    <div v-if="loadError" class="adm-banner is-warning" role="alert">
      <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
      <span>{{ $t('admin.navbar.error.load') }}<br><small>{{ loadError }}</small></span>
    </div>

    <div v-if="parameter?.name" class="adm-grid is-menu">
      <!-- Le menu tel qu'il s'affiche : on le modifie sur place -->
      <section class="adm-card adm-menu" :aria-label="$t('admin.navbar.editor.title')">
          <div class="adm-menu-head">
            <img src="/logo.png" alt="">
            <span class="adm-menu-brand">{{ parameter.name }}</span>
          </div>

          <p v-if="!menuItems.length" class="adm-menu-empty">{{ $t('admin.navbar.empty') }}</p>

          <div v-else class="adm-menu-list" @dragover="dragOverParentIndex = null">
            <div v-for="(item, index) in menuItems" :key="item" class="adm-menu-node" :class="{
              'is-drop-before': (draggingIndex !== null && dragOverIndex === index && draggingIndex > index) || (draggingSubIndex !== null && dragOverIndex === index),
              'is-drop-after': draggingIndex !== null && dragOverIndex === index && draggingIndex < index,
              'is-dragging': draggingIndex === index
            }" :draggable="!renaming" @dragstart="onDragStart(index, $event)" @dragover="onDragOver(index, $event)"
              @dragleave="onDragLeave(index, $event)" @dragend="clearDragState" @drop="onDrop(index, $event)">
              <div class="adm-menu-link" :class="{ 'is-active': selectedItem === item, 'is-divider': item.divider }"
                role="button" tabindex="0" :title="entryMeta(item)" @click="selectItem(item)"
                @keydown.enter.self.prevent="selectItem(item)">
                <span class="adm-menu-grip" :title="$t('admin.navbar.actions.order')"><i
                    class="bi bi-grip-vertical" aria-hidden="true"></i></span>
                <span v-if="item.divider" class="adm-menu-rule" aria-hidden="true"></span>
                <template v-else>
                  <i class="adm-menu-icon" :class="menuIcon(item, index)" aria-hidden="true"></i>
                  <input v-model="item.name" type="text" class="adm-menu-name"
                    :placeholder="$t('admin.navbar.untitled')" :aria-label="$t('admin.navbar.fields.name')"
                    @click.stop @focus="startRename(item)" @blur="renaming = false"
                    @keydown.enter.prevent="$event.target.blur()">
                  <i v-if="isIncomplete(item)" class="bi bi-exclamation-circle-fill adm-menu-warn"
                    :title="$t('admin.navbar.status.incompleteEntry')"></i>
                  <i v-if="item.subitems" class="bi bi-chevron-down adm-menu-mark" aria-hidden="true"></i>
                  <i v-else-if="item.external" class="bi bi-box-arrow-up-right adm-menu-mark" aria-hidden="true"></i>
                </template>
                <span class="adm-menu-tools">
                  <button v-if="item.subitems" type="button" :title="$t('admin.navbar.actions.addSubitem')"
                    :aria-label="$t('admin.navbar.actions.addSubitem')" @click.stop="addSubMenuItem(item)">
                    <i class="bi bi-plus-lg"></i>
                  </button>
                  <button type="button" class="is-danger" :title="$t('global.remove')"
                    :aria-label="$t('global.remove')" @click.stop="handleRemoveItem(menuItems, index)">
                    <i class="bi bi-trash3"></i>
                  </button>
                </span>
              </div>

              <!-- Liens du sous-menu, toujours dépliés pour rester modifiables -->
              <div v-if="item.subitems" class="adm-menu-sub"
                :class="{ 'is-drop-target': dragOverParentIndex === index && dragOverSubIndex === -1 }"
                @dragover.prevent.stop="onSubListDragOver(index, $event)" @dragleave.stop="onSubListDragLeave"
                @drop.stop="onSubListDrop(index, $event)">
                <div v-for="(subitem, subindex) in item.subitems" :key="subitem" class="adm-menu-node" :class="{
                  'is-drop-before': (draggingSubIndex !== null && dragOverParentIndex === index && dragOverSubIndex === subindex && (draggingParentIndex !== index || draggingSubIndex > subindex)) || (draggingIndex !== null && dragOverParentIndex === index && dragOverSubIndex === subindex),
                  'is-drop-after': draggingSubIndex !== null && dragOverParentIndex === index && dragOverSubIndex === subindex && draggingParentIndex === index && draggingSubIndex < subindex,
                  'is-dragging': draggingSubIndex === subindex && draggingParentIndex === index
                }" :draggable="!renaming" @dragstart.stop="onSubDragStart(index, subindex, $event)"
                  @dragover.stop="onSubDragOver(index, subindex, $event)"
                  @dragleave.stop="onSubDragLeave(index, subindex, $event)" @dragend.stop="clearDragState"
                  @drop.stop="onSubDrop(index, subindex, $event)">
                  <div class="adm-menu-link"
                    :class="{ 'is-active': selectedItem === subitem, 'is-divider': subitem.divider }" role="button"
                    tabindex="0" :title="entryMeta(subitem)" @click.stop="selectItem(subitem, item)"
                    @keydown.enter.self.prevent.stop="selectItem(subitem, item)">
                    <span class="adm-menu-grip" :title="$t('admin.navbar.actions.order')"><i
                        class="bi bi-grip-vertical" aria-hidden="true"></i></span>
                    <span v-if="subitem.divider" class="adm-menu-rule" aria-hidden="true"></span>
                    <template v-else>
                      <i v-if="subitem.icon" class="adm-menu-icon" :class="subitem.icon" aria-hidden="true"></i>
                      <input v-model="subitem.name" type="text" class="adm-menu-name"
                        :placeholder="$t('admin.navbar.untitled')" :aria-label="$t('admin.navbar.fields.name')"
                        @click.stop @focus="startRename(subitem, item)" @blur="renaming = false"
                        @keydown.enter.prevent="$event.target.blur()">
                      <i v-if="isIncomplete(subitem)" class="bi bi-exclamation-circle-fill adm-menu-warn"
                        :title="$t('admin.navbar.status.incompleteEntry')"></i>
                      <i v-if="subitem.external" class="bi bi-box-arrow-up-right adm-menu-mark" aria-hidden="true"></i>
                    </template>
                    <span class="adm-menu-tools">
                      <button type="button" class="is-danger" :title="$t('global.remove')"
                        :aria-label="$t('global.remove')"
                        @click.stop="handleRemoveItem(item.subitems, subindex, item)">
                        <i class="bi bi-trash3"></i>
                      </button>
                    </span>
                  </div>
                </div>

                <button v-if="draggingIndex === null && draggingSubIndex === null" type="button"
                  class="adm-menu-add is-sub" @click.stop="addSubMenuItem(item)">
                  <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ $t('admin.navbar.actions.addSubitem') }}
                </button>

                <!-- Zone de dépôt en fin de sous-menu -->
                <div
                  v-if="dragOverParentIndex === index && (draggingIndex !== null || (draggingParentIndex !== null && draggingParentIndex !== index))"
                  class="adm-menu-drop" :class="{ 'is-over': dragOverSubIndex === -1 }"
                  @dragover.prevent.stop="onSubListDragOver(index, $event)" @dragleave.stop="onSubListDragLeave"
                  @drop.stop="onSubListDrop(index, $event)">
                  <i class="bi bi-plus-circle-dotted" aria-hidden="true"></i>{{ $t('admin.navbar.actions.dropAtEnd') }}
                </div>
              </div>
            </div>

            <!-- Zone de dépôt en fin de menu, pour sortir un lien d'un sous-menu -->
            <div v-if="draggingSubIndex !== null && draggingParentIndex !== null" class="adm-menu-drop"
              :class="{ 'is-over': dragOverMainEnd }" @dragover.prevent="dragOverMainEnd = true"
              @dragleave="dragOverMainEnd = false" @drop="onMainEndDrop($event)">
              <i class="bi bi-plus-circle-dotted" aria-hidden="true"></i>{{ $t('admin.navbar.actions.dropAtEnd') }}
            </div>
          </div>

          <button type="button" class="adm-menu-add" @click="addMenuItem('end')">
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ $t(menuItems.length ? 'admin.navbar.actions.add' : 'admin.navbar.actions.addFirst') }}
          </button>
      </section>

      <div class="adm-stack">
        <!-- Réglages de l'entrée sélectionnée -->
        <AdminCard :title="$t('admin.navbar.config.title')" :hint="$t('admin.navbar.config.help')">
          <div v-if="!selectedItem" class="adm-empty">
            <span class="adm-empty-icon"><i class="bi bi-cursor" aria-hidden="true"></i></span>
            <p class="adm-empty-text">{{ $t('admin.navbar.config.noSelection') }}</p>
          </div>

          <form v-else class="adm-form" @submit.prevent>
            <div class="adm-field">
              <span class="adm-label">{{ $t('admin.navbar.fields.type') }}</span>
              <div class="adm-filters" role="group" :aria-label="$t('admin.navbar.fields.type')">
                <template v-if="!selectedParentItem">
                  <button v-for="type in ENTRY_TYPES" :key="type.id" type="button"
                    :class="{ 'is-active': itemType(selectedItem) === type.id }"
                    @click="setItemType(selectedItem, type.id)">
                    <i :class="type.icon" aria-hidden="true"></i>{{ $t(`admin.navbar.types.${type.id}`) }}
                  </button>
                </template>
                <template v-else>
                  <button type="button" :class="{ 'is-active': !selectedItem.divider }"
                    @click="setSubitemType(selectedItem, false)">
                    <i class="bi bi-link-45deg" aria-hidden="true"></i>{{ $t('admin.navbar.types.link') }}
                  </button>
                  <button type="button" :class="{ 'is-active': selectedItem.divider }"
                    @click="setSubitemType(selectedItem, true)">
                    <i class="bi bi-hr" aria-hidden="true"></i>{{ $t('admin.navbar.types.divider') }}
                  </button>
                </template>
              </div>
            </div>

            <p v-if="selectedItem.divider" class="adm-note">
              <i class="bi bi-hr" aria-hidden="true"></i>
              <span>{{ $t('admin.navbar.config.dividerHelp') }}</span>
            </p>

            <template v-else>
              <div class="adm-field">
                <label class="adm-label" for="NavName">{{ $t('admin.navbar.fields.name') }}</label>
                <input id="NavName" v-model="selectedItem.name" type="text" class="adm-input"
                  :placeholder="$t('admin.navbar.fields.namePlaceholder')">
              </div>

              <div class="adm-field">
                <label class="adm-label" for="NavIcon">{{ $t('admin.navbar.fields.icon') }}</label>
                <AdminIconPicker id="NavIcon" v-model="selectedItem.icon" />
                <p class="adm-help">
                  {{ $t('admin.navbar.fields.iconHelp') }}
                  <a v-for="resource in resourceLinks" :key="resource.labelKey" :href="resource.href" class="adm-link ms-1"
                    target="_blank" rel="noreferrer">{{ $t(resource.labelKey) }}</a>
                </p>
              </div>

              <!-- Destination : seulement pour un lien -->
              <template v-if="!selectedItem.subitems">
                <div class="adm-field">
                  <span class="adm-label">{{ $t('admin.navbar.fields.destination') }}</span>
                  <div class="adm-filters" role="group" :aria-label="$t('admin.navbar.fields.destination')">
                    <button type="button" :class="{ 'is-active': !selectedItem.external }"
                      @click="setExternal(selectedItem, false)">
                      <i class="bi bi-grid-1x2" aria-hidden="true"></i>{{ $t('admin.navbar.destinations.internal') }}
                    </button>
                    <button type="button" :class="{ 'is-active': selectedItem.external }"
                      @click="setExternal(selectedItem, true)">
                      <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>{{ $t('admin.navbar.destinations.external') }}
                    </button>
                  </div>
                </div>

                <div v-if="selectedItem.external" class="adm-field">
                  <label class="adm-label" for="NavExternal">{{ $t('admin.navbar.fields.externalUrl') }}</label>
                  <input id="NavExternal" v-model="selectedItem.link" type="url" class="adm-input"
                    placeholder="https://example.com">
                  <label class="adm-switch mt-1">
                    <input v-model="selectedItem.newtab" type="checkbox" role="switch">
                    <span class="adm-switch-track"></span>
                    <span class="adm-switch-label">{{ $t('admin.navbar.fields.newtab') }}</span>
                  </label>
                </div>

                <div v-else class="adm-field">
                  <label class="adm-label" for="NavView">{{ $t('admin.navbar.fields.view') }}</label>
                  <select id="NavView" class="adm-input"
                    :value="selectedItem._customInternal || (selectedItem.link && !isKnownInternalView(selectedItem.link)) ? '__custom__' : selectedItem.link"
                    @change="changeInternalDestination(selectedItem, $event)">
                    <option value="">{{ $t('admin.navbar.destinations.chooseView') }}</option>
                    <option v-for="view in views" :key="view.id" :value="`/view/${view.id}`">{{ view.name }}</option>
                    <option value="__custom__">{{ $t('admin.navbar.destinations.custom') }}</option>
                  </select>
                  <input
                    v-if="selectedItem._customInternal || (selectedItem.link && !isKnownInternalView(selectedItem.link))"
                    v-model="selectedItem.link" type="text" class="adm-input"
                    :placeholder="$t('admin.navbar.fields.linkPlaceholder')">
                </div>
              </template>

              <p v-else class="adm-note">
                <i class="bi bi-diagram-2" aria-hidden="true"></i>
                <span>{{ $t('admin.navbar.config.submenuHelp') }}</span>
              </p>
            </template>
          </form>
        </AdminCard>

      </div>
    </div>

    <div v-else class="adm-skeleton" aria-hidden="true"></div>
  </AdminPage>
</template>
