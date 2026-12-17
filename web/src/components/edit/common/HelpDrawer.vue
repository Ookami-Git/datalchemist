<script setup>
// Aide-mémoire des éditeurs : un tiroir à droite, sans voile, pour continuer à
// écrire pendant qu'on lit. Recherche sur toutes les rubriques, et chaque
// extrait se copie ou s'insère au curseur.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { topicsFor } from './helpTopics.js';

const props = defineProps({
  context: { type: String, default: 'item' },
  // Rubriques autorisées ; null : toutes celles du contexte.
  sections: { type: Array, default: null },
  // Fichier en cours d'édition ('html' ou 'js') : ses rubriques passent devant.
  kind: { type: String, default: null },
  // L'écran sait insérer un extrait au curseur.
  canInsert: { type: Boolean, default: false },
});

const open = defineModel('open', { type: Boolean, default: false });
const emit = defineEmits(['insert']);

const { t } = useI18n();

const topics = computed(() => topicsFor({ context: props.context, sections: props.sections, kind: props.kind }));
const activeKey = ref('');
const query = ref('');
const searchInput = ref(null);
const copiedId = ref('');
const insertedId = ref('');

const activeTopic = computed(() => topics.value.find((topic) => topic.key === activeKey.value) || topics.value[0] || null);

const label = (holder, field = 'title') => (holder[`${field}Key`] ? t(holder[`${field}Key`]) : holder[field] || '');

const normalize = (value) => String(value || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '');

function entryMatches(entry, needle) {
  return [entry.name, label(entry), label(entry, 'desc'), entry.code, ...(entry.examples || [])]
    .some((text) => normalize(text).includes(needle));
}

// En recherche, on parcourt toutes les rubriques ; sinon, la rubrique choisie.
const shownTopics = computed(() => {
  const needle = normalize(query.value.trim());
  if (!needle) return activeTopic.value ? [activeTopic.value] : [];

  return topics.value
    .map((topic) => {
      const topicHit = normalize(label(topic)).includes(needle);
      return { ...topic, entries: topicHit ? topic.entries : topic.entries.filter((entry) => entryMatches(entry, needle)) };
    })
    .filter((topic) => topic.entries.length || normalize(label(topic)).includes(needle));
});

const entryId = (topic, index) => `${topic.key}:${index}`;

async function copy(id, text) {
  try {
    await navigator.clipboard.writeText(text);
    copiedId.value = id;
    setTimeout(() => { if (copiedId.value === id) copiedId.value = ''; }, 1500);
  } catch (error) {
    console.error('Unable to copy the snippet', error);
  }
}

function insert(id, entry) {
  emit('insert', { text: entry.insert || entry.code, kind: entry.kind || null });
  insertedId.value = id;
  setTimeout(() => { if (insertedId.value === id) insertedId.value = ''; }, 1500);
}

function onKeydown(event) {
  if (event.key === 'F1') {
    event.preventDefault();
    open.value = !open.value;
    return;
  }
  if (event.key === 'Escape' && open.value) {
    // Les autres fenêtres de l'écran écoutent aussi Échap : on ferme d'abord l'aide.
    event.stopImmediatePropagation();
    open.value = false;
  }
}

watch(open, (isOpen) => {
  if (!isOpen) return;
  if (!topics.value.some((topic) => topic.key === activeKey.value)) {
    activeKey.value = topics.value[0]?.key || '';
  }
  nextTick(() => searchInput.value?.focus());
});

// La rubrique en tête change avec l'onglet : on la suit tant que l'aide est fermée.
watch(() => props.kind, () => {
  if (!open.value) activeKey.value = topics.value[0]?.key || '';
});

onMounted(() => window.addEventListener('keydown', onKeydown, true));
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown, true));
</script>

<style>
@import url("highlight.js/styles/atom-one-dark.min.css");
</style>

<template>
  <Transition name="help-drawer">
    <aside v-if="open" class="help-drawer adm-scope" role="complementary" :aria-label="$t('edit.help.title')">
      <header class="help-drawer-head">
        <div class="help-drawer-title">
          <i class="bi bi-life-preserver" aria-hidden="true"></i>
          <h2>{{ $t('edit.help.title') }}</h2>
          <button type="button" class="adm-action" :title="$t('global.close')" :aria-label="$t('global.close')"
            @click="open = false">
            <i class="bi bi-x-lg" aria-hidden="true"></i>
          </button>
        </div>
        <label class="help-drawer-search">
          <i class="bi bi-search" aria-hidden="true"></i>
          <input ref="searchInput" v-model="query" type="search" class="adm-input" :placeholder="$t('edit.help.search')"
            :aria-label="$t('edit.help.search')" autocomplete="off" spellcheck="false">
        </label>
        <nav v-if="!query.trim() && topics.length > 1" class="help-drawer-topics" :aria-label="$t('edit.help.topics')">
          <button v-for="topic in topics" :key="topic.key" type="button"
            :class="{ 'is-active': topic.key === activeTopic?.key }" :aria-pressed="topic.key === activeTopic?.key"
            @click="activeKey = topic.key">
            <i :class="topic.icon" aria-hidden="true"></i>{{ label(topic) }}
          </button>
        </nav>
      </header>

      <div class="help-drawer-body">
        <p v-if="!shownTopics.length" class="adm-none">{{ $t('edit.help.empty', { query: query.trim() }) }}</p>

        <section v-for="topic in shownTopics" :key="topic.key" class="help-topic">
          <h3 v-if="query.trim() || topics.length === 1" class="help-topic-title">
            <i :class="topic.icon" aria-hidden="true"></i>{{ label(topic) }}
          </h3>
          <p v-if="topic.descKey" class="help-topic-desc">{{ $t(topic.descKey) }}</p>
          <a v-if="topic.link" class="help-link" :href="topic.link" target="_blank" rel="noopener">
            <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>{{ $t('edit.help.full_doc') }}
          </a>
          <h4 v-if="topic.groupKey && topic.entries.length" class="help-group">{{ $t(topic.groupKey) }}</h4>

          <template v-for="(entry, index) in topic.entries" :key="entryId(topic, index)">
            <template v-if="entry.groupKey">
              <h4 class="help-group">{{ $t(entry.groupKey) }}</h4>
              <p v-if="entry.groupDescKey" class="help-topic-desc">{{ $t(entry.groupDescKey) }}</p>
            </template>

            <article class="help-entry">
              <div v-if="entry.name || label(entry) || entry.scopeKey" class="help-entry-head">
                <code v-if="entry.name">{{ entry.name }}</code>
                <strong v-else-if="label(entry)">{{ label(entry) }}</strong>
                <span v-if="entry.scopeKey" class="help-entry-scope">{{ $t(entry.scopeKey) }}</span>
              </div>
              <p v-if="entry.descKey" class="help-entry-desc">
                {{ $t(entry.descKey) }}
                <a v-if="entry.link && entry.descKey" :href="entry.link" target="_blank" rel="noopener">{{ entry.linkLabel }}</a>
              </p>
              <a v-else-if="entry.link" class="help-link" :href="entry.link" target="_blank" rel="noopener">
                <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>{{ entry.linkLabel }}
              </a>

              <div class="help-code">
                <highlightjs :language="entry.lang" :code="entry.code" />
                <div class="help-code-actions">
                  <button v-if="canInsert" type="button" class="help-code-btn is-main"
                    @click="insert(entryId(topic, index), entry)">
                    <i :class="insertedId === entryId(topic, index) ? 'bi bi-check2' : 'bi bi-box-arrow-in-left'"
                      aria-hidden="true"></i>
                    {{ insertedId === entryId(topic, index) ? $t('edit.help.inserted') : $t('edit.help.insert') }}
                  </button>
                  <button type="button" class="help-code-btn" @click="copy(entryId(topic, index), entry.code)">
                    <i :class="copiedId === entryId(topic, index) ? 'bi bi-check2' : 'bi bi-clipboard'"
                      aria-hidden="true"></i>
                    {{ copiedId === entryId(topic, index) ? $t('global.copied') : $t('global.copy') }}
                  </button>
                </div>
              </div>

              <details v-if="entry.examples?.length" class="help-examples">
                <summary>{{ $t('edititem.global.examples') }} ({{ entry.examples.length }})</summary>
                <highlightjs v-for="example in entry.examples" :key="example" :language="entry.lang" :code="example" />
              </details>
            </article>
          </template>

          <p v-if="topic.noteKey" class="help-topic-desc">{{ $t(topic.noteKey) }}</p>
        </section>
      </div>
    </aside>
  </Transition>
</template>

<style scoped>
.help-drawer {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  z-index: 1045;
  display: flex;
  flex-direction: column;
  width: min(34rem, 100vw);
  border-left: 1px solid var(--adm-line);
  background: var(--bs-body-bg);
  box-shadow: -1.5rem 0 3rem rgba(0, 0, 0, 0.28);
}

.help-drawer-enter-active,
.help-drawer-leave-active {
  transition: transform 0.2s ease, opacity 0.2s ease;
}

.help-drawer-enter-from,
.help-drawer-leave-to {
  opacity: 0;
  transform: translateX(2rem);
}

.help-drawer-head {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1rem 1.15rem 0.85rem;
  border-bottom: 1px solid var(--adm-line);
}

.help-drawer-title {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  color: var(--adm-ink);
}

.help-drawer-title > .bi {
  color: rgb(59, 130, 246);
  font-size: 1.15rem;
}

.help-drawer-title h2 {
  flex: 1 1 auto;
  margin: 0;
  font-size: 1.1rem;
  font-weight: 700;
}

.help-drawer-search {
  position: relative;
  display: block;
  margin: 0;
}

.help-drawer-search .bi {
  position: absolute;
  top: 50%;
  left: 0.8rem;
  color: var(--adm-soft);
  transform: translateY(-50%);
  pointer-events: none;
}

.help-drawer-search .adm-input {
  width: 100%;
  padding-left: 2.3rem;
}

.help-drawer-topics {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.help-drawer-topics button {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.3rem 0.7rem;
  border: 1px solid var(--adm-line);
  border-radius: 999px;
  background: transparent;
  color: var(--adm-soft);
  font-size: 0.82rem;
  font-weight: 600;
  transition: background-color 0.15s ease, border-color 0.15s ease, color 0.15s ease;
}

.help-drawer-topics button:hover {
  color: var(--adm-ink);
}

.help-drawer-topics button.is-active {
  border-color: rgba(59, 130, 246, 0.6);
  background: rgba(59, 130, 246, 0.16);
  color: rgb(59, 130, 246);
}

.help-drawer-body {
  flex: 1 1 auto;
  padding: 1rem 1.15rem 2rem;
  overflow-y: auto;
}

.help-topic + .help-topic {
  margin-top: 1.5rem;
  padding-top: 1.25rem;
  border-top: 1px solid var(--adm-line);
}

.help-topic-title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0 0 0.6rem;
  color: var(--adm-ink);
  font-size: 1rem;
  font-weight: 700;
}

.help-topic-desc {
  margin: 0 0 0.6rem;
  color: var(--adm-soft);
  font-size: 0.88rem;
  line-height: 1.45;
}

.help-link {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-bottom: 0.6rem;
  font-size: 0.85rem;
  font-weight: 600;
  text-decoration: none;
}

.help-link:hover {
  text-decoration: underline;
}

.help-group {
  margin: 1.25rem 0 0.5rem;
  color: var(--adm-soft);
  font-size: 0.75rem;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.help-entry {
  padding: 0.85rem 0;
  border-top: 1px solid var(--adm-line);
}

.help-entry-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.3rem;
}

.help-entry-head code {
  color: rgb(59, 130, 246);
  font-size: 0.92rem;
  font-weight: 700;
}

.help-entry-head strong {
  color: var(--adm-ink);
  font-size: 0.9rem;
}

.help-entry-scope {
  margin-left: auto;
  padding: 0.1rem 0.5rem;
  border-radius: 999px;
  background: var(--adm-fill);
  color: var(--adm-soft);
  font-size: 0.72rem;
  font-weight: 600;
}

.help-entry-desc {
  margin: 0 0 0.5rem;
  font-size: 0.88rem;
  line-height: 1.45;
}

/* L'extrait et ses actions forment un seul bloc ; le code passe à la ligne au
   lieu de défiler horizontalement. */
.help-code {
  border-radius: 0.6rem;
  background: #282c34;
  overflow: hidden;
}

.help-code :deep(pre),
.help-examples :deep(pre) {
  margin: 0;
}

.help-code :deep(code.hljs),
.help-examples :deep(code.hljs) {
  padding: 0.7rem 0.85rem;
  background: transparent;
  font-size: 0.82rem;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.help-code-actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.35rem;
  padding: 0 0.5rem 0.5rem;
}

.help-code-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.25rem 0.65rem;
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-radius: 0.45rem;
  background: rgba(255, 255, 255, 0.06);
  color: #d7dae0;
  font-size: 0.78rem;
  font-weight: 600;
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.help-code-btn:hover {
  border-color: rgba(255, 255, 255, 0.4);
  background: rgba(255, 255, 255, 0.14);
}

.help-code-btn.is-main {
  border-color: rgba(59, 130, 246, 0.7);
  background: rgba(59, 130, 246, 0.28);
  color: #fff;
}

.help-code-btn.is-main:hover {
  background: rgba(59, 130, 246, 0.45);
}

.help-examples {
  margin-top: 0.5rem;
}

.help-examples summary {
  color: var(--adm-soft);
  font-size: 0.82rem;
  font-weight: 600;
  cursor: pointer;
}

.help-examples :deep(pre) {
  margin-top: 0.4rem;
  border-radius: 0.6rem;
  background: #282c34;
  overflow: hidden;
}
</style>
