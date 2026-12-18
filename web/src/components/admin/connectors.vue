<script setup>
import { computed, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import axios from 'axios';
import ConnectorGitlab from './ConnectorGitlab.vue';
import ConnectorLdap from './ConnectorLdap.vue';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import AdminDialog from './ui/AdminDialog.vue';
import AdminSecret from './ui/AdminSecret.vue';
import AdminTip from './ui/AdminTip.vue';
import { SECTIONS } from './ui/sections.js';
import { CONNECTOR_COLORS, TONES } from './ui/tones.js';

const apiUrl = inject('apiUrl');
const i18n = inject('i18n');

const section = SECTIONS.connectors;
const save = inject('save');
const route = useRoute();
const router = useRouter();

save.value.safe();

// La liste des connecteurs est la vue par défaut ; le connecteur ouvert est
// porté par l'URL (?connector=git) pour que l'éditeur puisse y renvoyer.
const CONNECTORS = [
    { id: 'git', icon: 'bi bi-git', titleKey: 'admin.connectors.git.cardTitle', descriptionKey: 'admin.connectors.git.cardDescription' },
    { id: 'gitlab', icon: 'bi bi-gitlab', titleKey: 'admin.connectors.gitlab.cardTitle', descriptionKey: 'admin.connectors.gitlab.cardDescription' },
    { id: 'ldap', icon: 'bi bi-diagram-3-fill', titleKey: 'admin.connectors.ldap.cardTitle', descriptionKey: 'admin.connectors.ldap.cardDescription' },
];

const selected = computed(() => CONNECTORS.find((connector) => connector.id === route.query.connector) || null);

function openConnector(id) {
    router.push({ name: 'admin', params: { page: 'connectors' }, query: { connector: id } });
}

function backToList() {
    router.push({ name: 'admin', params: { page: 'connectors' } });
}

const PROVIDERS = [
    { id: 'gitlab', label: 'GitLab', icon: 'bi bi-gitlab' },
    { id: 'github', label: 'GitHub', icon: 'bi bi-github' },
    { id: 'other', label: 'Autre', icon: 'bi bi-git' },
];

const KIND_ICONS = {
    source: 'bi bi-plug-fill',
    item: 'bi bi-box-seam-fill',
    view: 'bi bi-grid-1x2-fill',
    secret: 'bi bi-shield-lock-fill',
};

// Teinte de la pastille de chaque nature d'élément en conflit.
const KIND_HUES = { source: 215, item: 150, view: 190, secret: 40 };

const DIRECTION_ICONS = {
    merge: 'bi bi-intersect',
    local: 'bi bi-hdd-fill',
    remote: 'bi bi-git',
};

const emptyForm = () => ({
    url: '',
    branch: 'main',
    directory: '',
    provider: 'gitlab',
    username: '',
    author_name: '',
    author_email: '',
    poll_interval: 60,
    proxy: '',
    proxy_username: '',
});

const emptyCredentials = () => ({ token: '', passphrase: '', webhook_secret: '', proxy_password: '' });
const emptyClear = () => ({ token: false, passphrase: false, webhook_secret: false, proxy_password: false });

const settings = ref(null);
const status = ref(null);
// La liste affiche l'état de chaque connecteur : celui de GitLab est chargé
// ici, son écran de configuration se débrouille ensuite tout seul.
const gitlab = ref(null);
// Le connecteur LDAP n'a pas de route dédiée : son état se lit dans les
// paramètres `ldap_*` de l'instance.
const ldap = ref(null);
const form = ref(emptyForm());
const original = ref(null);
const credentials = ref(emptyCredentials());
const clear = ref(emptyClear());

const loading = ref(true);
const saving = ref(false);
const testing = ref(false);
const syncing = ref(false);
const enabling = ref(false);
const disabling = ref(false);
const error = ref('');
const notice = ref('');
const testResult = ref(null);

const enableModal = ref(null);
const disableModal = ref(false);
const conflictModal = ref(null);
const resolving = ref('');

let statusTimer = null;

const available = computed(() => status.value?.available !== false);
const enabled = computed(() => Boolean(status.value?.enabled));
const conflicts = computed(() => status.value?.conflicts || []);
const warnings = computed(() => status.value?.warnings || []);

const credentialsDirty = computed(() =>
    Object.values(credentials.value).some((value) => value !== '') ||
    Object.values(clear.value).some(Boolean)
);

const formDirty = computed(() => {
    if (!original.value) {
        return false;
    }
    return Object.keys(form.value).some((key) => `${form.value[key]}` !== `${original.value[key]}`);
});

const dirty = computed(() => formDirty.value || credentialsDirty.value);

const stateChip = computed(() => {
    if (!status.value) {
        return { key: 'disabled', color: TONES.off, icon: 'bi bi-hourglass' };
    }
    if (!enabled.value) {
        return { key: 'disabled', color: TONES.off, icon: 'bi bi-pause-circle' };
    }
    if (status.value.running) {
        return { key: 'running', color: TONES.info, icon: 'bi bi-arrow-repeat' };
    }
    if (status.value.last_error) {
        return { key: 'error', color: TONES.danger, icon: 'bi bi-x-octagon-fill' };
    }
    if (conflicts.value.length > 0) {
        return { key: 'conflicts', color: TONES.warn, icon: 'bi bi-exclamation-triangle-fill' };
    }
    return { key: 'enabled', color: TONES.ok, icon: 'bi bi-check-circle-fill' };
});

const webhookUrl = computed(() => `${window.location.origin}${window.location.pathname}api/webhook/git`);

function clone(data) {
    return JSON.parse(JSON.stringify(data));
}

function messageFrom(requestError, fallback) {
    return requestError?.response?.data?.error || requestError?.message || fallback;
}

function applySettings(data) {
    settings.value = data;
    form.value = { ...emptyForm(), ...(data?.config || {}) };
    original.value = clone(form.value);
    credentials.value = emptyCredentials();
    clear.value = emptyClear();
}

function credentialsPatch() {
    const patch = {};
    for (const field of Object.keys(credentials.value)) {
        if (credentials.value[field] !== '') {
            patch[field] = credentials.value[field];
        } else if (clear.value[field]) {
            patch[field] = '';
        }
    }
    return patch;
}

function requestBody() {
    return {
        config: { ...form.value, poll_interval: Number(form.value.poll_interval) || 60 },
        credentials: credentialsPatch(),
    };
}

async function fetchAll() {
    loading.value = true;
    try {
        const response = await axios.get(`${apiUrl}/connector/git`);
        applySettings(response.data.settings);
        status.value = response.data.status;
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Impossible de charger le connecteur');
    } finally {
        loading.value = false;
    }
}

async function fetchStatus() {
    try {
        const response = await axios.get(`${apiUrl}/connector/git/status`);
        status.value = response.data;
    } catch (requestError) {
        console.error('Failed to refresh git connector status', requestError);
    }
}

async function fetchGitlab() {
    try {
        const response = await axios.get(`${apiUrl}/connector/gitlab`);
        gitlab.value = response.data;
    } catch (requestError) {
        console.error('Failed to load gitlab connector', requestError);
    }
}

async function fetchLdap() {
    try {
        const response = await axios.get(`${apiUrl}/parameters/admin`);
        ldap.value = response.data;
    } catch (requestError) {
        console.error('Failed to load ldap connector', requestError);
    }
}

const ldapEnabled = computed(() => ldap.value?.ldap === true || ldap.value?.ldap === 'true');

// chips donne l'état à afficher sur la carte de chaque connecteur : chacun a
// le sien, seul le connecteur Git parle de conflits.
const chips = computed(() => {
    const state = gitlab.value?.status;
    let key = 'disabled';
    let color = TONES.off;
    let icon = 'bi bi-pause-circle';
    if (state?.enabled) {
        key = state.last_error ? 'error' : 'enabled';
        color = state.last_error ? TONES.danger : TONES.ok;
        icon = state.last_error ? 'bi bi-x-octagon-fill' : 'bi bi-check-circle-fill';
    }
    return {
        git: {
            color: stateChip.value.color,
            icon: stateChip.value.icon,
            labelKey: `admin.connectors.git.state.${stateChip.value.key}`,
            params: { count: conflicts.value.length },
        },
        gitlab: { color, icon, labelKey: `admin.connectors.gitlab.state.${key}`, params: {} },
        ldap: ldapEnabled.value
            ? { color: TONES.ok, icon: 'bi bi-check-circle-fill', labelKey: 'admin.connectors.ldap.state.enabled', params: {} }
            : { color: TONES.off, icon: 'bi bi-pause-circle', labelKey: 'admin.connectors.ldap.state.disabled', params: {} },
    };
});

// Nombre de connecteurs en service, pour le bandeau de la liste.
const activeCount = computed(() =>
    [enabled.value, Boolean(gitlab.value?.status?.enabled), ldapEnabled.value].filter(Boolean).length
);

const conflictSubtitle = computed(() => {
    const conflict = conflictModal.value?.conflict;
    if (!conflict) {
        return '';
    }
    const kind = i18n.global.t(`admin.connectors.git.kinds.${conflict.kind}`);
    return `${kind} · ID ${conflict.id} · ${conflict.reason}`;
});

// targets résume la cible configurée de chaque connecteur, affichée sous sa
// carte.
const targets = computed(() => ({
    git: settings.value?.config?.url || '',
    gitlab: gitlab.value?.settings?.config?.url || '',
    ldap: ldap.value?.ldap_host ? `${ldap.value.ldap_host}:${ldap.value.ldap_port}` : '',
}));

async function saveSettings() {
    saving.value = true;
    error.value = '';
    notice.value = '';
    try {
        const response = await axios.put(`${apiUrl}/connector/git`, requestBody());
        applySettings(response.data.settings);
        status.value = response.data.status;
        notice.value = 'saved';
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Enregistrement impossible');
    } finally {
        saving.value = false;
    }
}

async function testConnection() {
    testing.value = true;
    testResult.value = null;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/test`, requestBody());
        testResult.value = response.data;
    } catch (requestError) {
        testResult.value = { reachable: false, error: messageFrom(requestError, 'Test impossible') };
    } finally {
        testing.value = false;
    }
}

async function requestEnable() {
    enabling.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/test`, { config: form.value, credentials: {} });
        const probe = response.data;
        if (!probe.reachable) {
            error.value = probe.error || 'Dépôt inaccessible';
            return;
        }
        if (probe.empty) {
            await enable('');
            return;
        }
        enableModal.value = { probe, direction: 'merge' };
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Activation impossible');
    } finally {
        enabling.value = false;
    }
}

async function enable(direction) {
    enabling.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/enable`, { direction });
        status.value = response.data;
        enableModal.value = null;
        await fetchAll();
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Activation impossible');
        await fetchStatus();
    } finally {
        enabling.value = false;
    }
}

function confirmEnable() {
    const direction = enableModal.value?.direction === 'merge' ? '' : enableModal.value?.direction;
    enable(direction);
}

async function disable() {
    disabling.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/disable`);
        status.value = response.data;
        disableModal.value = false;
        await fetchAll();
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Désactivation impossible');
    } finally {
        disabling.value = false;
    }
}

async function syncNow() {
    syncing.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/sync`);
        status.value = response.data;
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Synchronisation impossible');
        await fetchStatus();
    } finally {
        syncing.value = false;
    }
}

async function openConflict(conflict) {
    try {
        const response = await axios.get(`${apiUrl}/connector/git/conflict/${conflict.kind}/${conflict.id}`);
        conflictModal.value = response.data;
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Détail du conflit indisponible');
    }
}

async function resolve(conflict, keep) {
    resolving.value = `${conflict.kind}:${conflict.id}:${keep}`;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/git/conflict/${conflict.kind}/${conflict.id}/resolve`, { keep });
        status.value = response.data;
        conflictModal.value = null;
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Arbitrage impossible');
        await fetchStatus();
    } finally {
        resolving.value = '';
    }
}

function isResolving(conflict, keep) {
    return resolving.value === `${conflict.kind}:${conflict.id}:${keep}`;
}

function fileNames(detail) {
    const names = new Set([...Object.keys(detail?.local || {}), ...Object.keys(detail?.remote || {})]);
    return [...names].sort();
}

function editRoute(conflict) {
    switch (conflict.kind) {
        case 'source':
            return { name: 'editsource', params: { sourceid: conflict.id } };
        case 'item':
            return { name: 'edititem', params: { itemid: conflict.id } };
        case 'view':
            return { name: 'editview', params: { viewid: conflict.id } };
        default:
            return { name: 'edit', query: { tab: 'secrets' } };
    }
}

function formatDate(value) {
    if (!value) {
        return null;
    }
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function shortCommit(hash) {
    return hash ? hash.slice(0, 10) : '';
}

function kindIcon(kind) {
    return KIND_ICONS[kind] || 'bi bi-question-circle';
}

async function copyWebhookUrl() {
    try {
        await navigator.clipboard.writeText(webhookUrl.value);
        notice.value = 'copied';
    } catch (copyError) {
        console.error('Clipboard unavailable', copyError);
    }
}

// Les écrans GitLab et LDAP écrivent leur configuration eux-mêmes : au retour
// sur la liste, quel que soit le chemin, leurs cartes relisent leur état.
watch(selected, (current, previous) => {
    if (!current && previous) {
        fetchGitlab();
        fetchLdap();
    }
});

onMounted(async () => {
    await Promise.all([fetchAll(), fetchGitlab(), fetchLdap()]);
    statusTimer = window.setInterval(fetchStatus, 5000);
});

onBeforeUnmount(() => {
    if (statusTimer) {
        window.clearInterval(statusTimer);
    }
});
</script>

<template>
    <ConnectorGitlab v-if="selected?.id === 'gitlab'" @back="backToList" />

    <ConnectorLdap v-else-if="selected?.id === 'ldap'" @back="backToList" />

    <!-- Connecteur Git -->
    <AdminPage v-else-if="selected" :title="$t(selected.titleKey)" :subtitle="$t(selected.descriptionKey)"
        :icon="selected.icon" :color="CONNECTOR_COLORS.git" :back="$t('admin.connectors.header')" @back="backToList">
        <template #side>
            <span class="adm-pill" :style="{ '--adm-c': stateChip.color }">
                <i :class="stateChip.icon" aria-hidden="true"></i>
                {{ $t(`admin.connectors.git.state.${stateChip.key}`, { count: conflicts.length }) }}
            </span>
        </template>

        <div v-if="!available" class="adm-banner is-warning">
            <i class="bi bi-key-fill" aria-hidden="true"></i>
            <span>{{ $t('admin.connectors.unavailable') }}</span>
        </div>

        <div v-if="error" class="adm-banner is-danger" role="alert">
            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i>
            <span>{{ error }}</span>
            <button type="button" class="btn-close" :aria-label="$t('global.close')" @click="error = ''"></button>
        </div>

        <!-- Les conflits demandent une décision : ils passent avant le reste. -->
        <AdminCard v-if="conflicts.length" :title="$t('admin.connectors.git.conflicts.title')"
            :hint="$t('admin.connectors.git.conflicts.help')" flush :style="{ '--adm-c': TONES.warn }">
            <div class="adm-table-wrap">
                <table class="adm-table">
                    <thead>
                        <tr>
                            <th scope="col">{{ $t('admin.connectors.git.conflicts.entity') }}</th>
                            <th scope="col">{{ $t('admin.connectors.git.conflicts.reason') }}</th>
                            <th scope="col" class="is-end">{{ $t('admin.users.actions') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="conflict in conflicts" :key="`${conflict.kind}-${conflict.id}`">
                            <td>
                                <div class="adm-identity">
                                    <span class="adm-avatar is-square"
                                        :style="{ '--adm-h': KIND_HUES[conflict.kind] ?? 215 }" aria-hidden="true">
                                        <i :class="kindIcon(conflict.kind)"></i>
                                    </span>
                                    <div class="min-w-0">
                                        <RouterLink v-if="!conflict.local_deleted" :to="editRoute(conflict)"
                                            class="adm-identity-name adm-link">{{ conflict.name }}</RouterLink>
                                        <span v-else class="adm-identity-name">{{ conflict.name }}</span>
                                        <span class="adm-identity-meta">
                                            {{ $t(`admin.connectors.git.kinds.${conflict.kind}`) }} · ID {{ conflict.id }}
                                        </span>
                                    </div>
                                </div>
                            </td>
                            <td>{{ conflict.reason }}</td>
                            <td class="is-end">
                                <div class="adm-row-actions">
                                    <button type="button" class="adm-btn is-plain" @click="openConflict(conflict)">
                                        <i class="bi bi-arrow-left-right"></i>{{ $t('admin.connectors.git.actions.compare') }}
                                    </button>
                                    <button type="button" class="adm-btn is-soft" :style="{ '--adm-c': TONES.info }"
                                        :disabled="Boolean(resolving)" @click="resolve(conflict, 'local')">
                                        <span v-if="isResolving(conflict, 'local')" class="spinner-border" role="status"></span>
                                        <i v-else class="bi bi-hdd-fill"></i>{{ $t('admin.connectors.git.actions.keepLocal') }}
                                    </button>
                                    <button type="button" class="adm-btn is-soft" :disabled="Boolean(resolving)"
                                        @click="resolve(conflict, 'remote')">
                                        <span v-if="isResolving(conflict, 'remote')" class="spinner-border" role="status"></span>
                                        <i v-else class="bi bi-git"></i>{{ $t('admin.connectors.git.actions.keepRemote') }}
                                    </button>
                                </div>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </AdminCard>

        <div class="adm-grid is-wide-left">
            <!-- Configuration -->
            <AdminCard :title="$t('admin.connectors.git.title')" :hint="$t('admin.connectors.git.description')">
                <div v-if="loading" class="adm-skeleton" aria-hidden="true"></div>

                <form v-else class="adm-form" @submit.prevent>
                    <p class="adm-subtitle">{{ $t('admin.connectors.git.form.groups.repo') }}</p>
                    <div class="adm-field">
                        <span class="adm-label">{{ $t('admin.connectors.git.form.provider') }}</span>
                        <div class="adm-options">
                            <label v-for="provider in PROVIDERS" :key="provider.id" class="adm-option"
                                :class="{ 'is-active': form.provider === provider.id }">
                                <input type="radio" name="GitProvider" :value="provider.id" v-model="form.provider"
                                    :disabled="!available">
                                <i :class="provider.icon" aria-hidden="true"></i>
                                <strong>{{ provider.label }}</strong>
                            </label>
                        </div>
                    </div>
                    <div class="adm-field">
                        <label class="adm-label" for="GitUrl">{{ $t('admin.connectors.git.form.url') }}</label>
                        <input id="GitUrl" type="url" class="adm-input" v-model="form.url" :disabled="!available"
                            :placeholder="$t('admin.connectors.git.form.urlPlaceholder')">
                    </div>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="GitBranch">{{ $t('admin.connectors.git.form.branch') }}</label>
                            <input id="GitBranch" type="text" class="adm-input" v-model="form.branch"
                                :disabled="!available" placeholder="main">
                        </div>
                        <div class="adm-field">
                            <div class="adm-with-tip">
                                <label class="adm-label" for="GitDirectory">{{ $t('admin.connectors.git.form.directory') }}</label>
                                <AdminTip :text="$t('admin.connectors.git.form.directoryHelp')" />
                            </div>
                            <input id="GitDirectory" type="text" class="adm-input" v-model="form.directory"
                                :disabled="!available" placeholder="datalchemist">
                        </div>
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.git.form.groups.auth') }}</p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <div class="adm-with-tip">
                                <label class="adm-label" for="GitUsername">{{ $t('admin.connectors.git.form.username') }}</label>
                                <AdminTip :text="$t('admin.connectors.git.form.usernameHelp')" />
                            </div>
                            <input id="GitUsername" type="text" class="adm-input" v-model="form.username"
                                :disabled="!available" placeholder="git" autocomplete="off">
                        </div>
                        <AdminSecret id="GitToken" :label="$t('admin.connectors.git.form.token')"
                            v-model="credentials.token" v-model:clear="clear.token"
                            :is-set="Boolean(settings?.has_token)" :disabled="!available" />
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.proxy.title') }}</p>
                    <div class="adm-field">
                        <div class="adm-with-tip">
                            <label class="adm-label" for="GitProxy">{{ $t('admin.connectors.proxy.url') }}</label>
                            <AdminTip :text="$t('admin.connectors.proxy.urlHelp')" />
                        </div>
                        <input id="GitProxy" type="url" class="adm-input" v-model="form.proxy" :disabled="!available"
                            :placeholder="$t('admin.connectors.proxy.urlPlaceholder')" autocomplete="off">
                    </div>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <div class="adm-with-tip">
                                <label class="adm-label" for="GitProxyUsername">{{ $t('admin.connectors.proxy.username') }}</label>
                                <AdminTip :text="$t('admin.connectors.proxy.usernameHelp')" />
                            </div>
                            <input id="GitProxyUsername" type="text" class="adm-input" v-model="form.proxy_username"
                                :disabled="!available" autocomplete="off">
                        </div>
                        <AdminSecret id="GitProxyPassword" :label="$t('admin.connectors.proxy.password')"
                            v-model="credentials.proxy_password" v-model:clear="clear.proxy_password"
                            :is-set="Boolean(settings?.has_proxy_password)"
                            :disabled="!available" />
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.git.form.groups.sync') }}</p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="GitPoll">{{ $t('admin.connectors.git.form.pollInterval') }}</label>
                            <input id="GitPoll" type="number" min="10" step="10" class="adm-input"
                                v-model="form.poll_interval" :disabled="!available">
                        </div>
                        <AdminSecret id="GitWebhookSecret" :label="$t('admin.connectors.git.form.webhookSecret')"
                            v-model="credentials.webhook_secret" v-model:clear="clear.webhook_secret"
                            :is-set="Boolean(settings?.has_webhook_secret)" :disabled="!available"
                            :help="$t('admin.connectors.git.form.webhookHelp')" />
                    </div>
                    <div class="adm-input-group">
                        <input type="text" class="adm-input adm-mono" :value="webhookUrl" readonly
                            :aria-label="$t('admin.connectors.git.form.webhookSecret')">
                        <button type="button" class="adm-btn is-plain" @click="copyWebhookUrl">
                            <i :class="notice === 'copied' ? 'bi bi-clipboard-check' : 'bi bi-clipboard'"></i>
                            {{ notice === 'copied' ? $t('global.copied') : $t('global.copy') }}
                        </button>
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.git.form.groups.secrets') }}</p>
                    <AdminSecret id="GitPassphrase" :label="$t('admin.connectors.git.form.passphrase')"
                        v-model="credentials.passphrase" v-model:clear="clear.passphrase"
                        :is-set="Boolean(settings?.has_passphrase)" :disabled="!available"
                        :help="$t('admin.connectors.git.form.passphraseHelp')" />

                    <p class="adm-subtitle">{{ $t('admin.connectors.git.form.author') }}</p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="GitAuthorName">{{ $t('admin.connectors.git.form.authorName') }}</label>
                            <input id="GitAuthorName" type="text" class="adm-input" v-model="form.author_name"
                                :disabled="!available">
                        </div>
                        <div class="adm-field">
                            <label class="adm-label" for="GitAuthorEmail">{{ $t('admin.connectors.git.form.authorEmail') }}</label>
                            <input id="GitAuthorEmail" type="email" class="adm-input" v-model="form.author_email"
                                :disabled="!available">
                        </div>
                    </div>

                    <p v-if="testResult" class="adm-note"
                        :style="{ '--adm-c': testResult.reachable ? (testResult.branch_found || testResult.empty ? TONES.ok : TONES.warn) : TONES.danger }">
                        <template v-if="!testResult.reachable">
                            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i><span>{{ testResult.error }}</span>
                        </template>
                        <template v-else-if="testResult.empty">
                            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>
                            <span>{{ $t('admin.connectors.git.test.ok') }} — {{ $t('admin.connectors.git.test.empty') }}</span>
                        </template>
                        <template v-else-if="testResult.branch_found">
                            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>
                            <span>{{ $t('admin.connectors.git.test.ok') }} —
                                {{ $t('admin.connectors.git.test.branchFound', { branch: form.branch || 'main' }) }}</span>
                        </template>
                        <template v-else>
                            <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                            <span>{{ $t('admin.connectors.git.test.branchMissing', { branch: form.branch || 'main', branches: (testResult.branches || []).join(', ') || '—' }) }}</span>
                        </template>
                    </p>
                </form>

                <template v-if="!loading" #foot>
                    <span v-if="notice === 'saved'" class="adm-inline-status">
                        <i class="bi bi-check2"></i>{{ $t('admin.connectors.git.saved') }}
                    </span>
                    <button type="button" class="adm-btn is-plain" :disabled="!available || testing || !form.url"
                        @click="testConnection">
                        <span v-if="testing" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-wifi"></i>{{ $t('admin.connectors.git.actions.test') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" :disabled="!available || saving || !dirty"
                        @click="saveSettings">
                        <span v-if="saving" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-check-lg"></i>{{ $t('admin.connectors.git.actions.save') }}
                    </button>
                </template>
            </AdminCard>

            <!-- État -->
            <AdminCard :title="$t('admin.connectors.git.status.title')">
                <div class="adm-form">
                    <dl class="adm-facts">
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.git.status.lastSync') }}</dt>
                            <dd>{{ formatDate(status?.last_sync_at) || $t('admin.connectors.git.status.never') }}</dd>
                        </div>
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.git.status.lastCommit') }}</dt>
                            <dd>
                                <code v-if="status?.last_commit" :title="status.last_commit">{{ shortCommit(status.last_commit) }}</code>
                                <span v-else>—</span>
                                <small v-if="status?.last_sync_at">
                                    {{ status.last_pushed }} {{ $t('admin.connectors.git.status.pushed') }},
                                    {{ status.last_pulled }} {{ $t('admin.connectors.git.status.pulled') }}
                                </small>
                            </dd>
                        </div>
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.git.conflicts.title') }}</dt>
                            <dd>{{ conflicts.length || $t('admin.connectors.git.conflicts.empty') }}</dd>
                        </div>
                        <div v-if="status?.last_error" class="adm-fact is-danger">
                            <dt>{{ $t('admin.connectors.git.status.lastError') }}</dt>
                            <dd>
                                {{ status.last_error }}
                                <small>{{ formatDate(status.last_error_at) }}</small>
                            </dd>
                        </div>
                    </dl>

                    <div v-if="warnings.length" class="adm-note" :style="{ '--adm-c': TONES.warn }">
                        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                        <div>
                            <strong>{{ $t('admin.connectors.git.status.warnings') }}</strong>
                            <ul class="mb-0 ps-3">
                                <li v-for="warning in warnings" :key="warning">{{ warning }}</li>
                            </ul>
                        </div>
                    </div>

                    <p v-if="!enabled && dirty" class="adm-help">{{ $t('admin.connectors.git.status.saveFirst') }}</p>
                </div>

                <template #foot>
                    <button v-if="!enabled" type="button" class="adm-btn is-primary" :style="{ '--adm-c': TONES.ok }"
                        :disabled="!available || enabling || dirty || !form.url" @click="requestEnable">
                        <span v-if="enabling" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-play-circle-fill"></i>{{ $t('admin.connectors.git.actions.enable') }}
                    </button>
                    <template v-else>
                        <button type="button" class="adm-btn is-plain" :disabled="disabling" @click="disableModal = true">
                            <i class="bi bi-stop-circle"></i>{{ $t('admin.connectors.git.actions.disable') }}
                        </button>
                        <button type="button" class="adm-btn is-primary" :disabled="syncing || status?.running"
                            @click="syncNow">
                            <span v-if="syncing || status?.running" class="spinner-border" role="status"></span>
                            <i v-else class="bi bi-arrow-repeat"></i>{{ $t('admin.connectors.git.actions.sync') }}
                        </button>
                    </template>
                </template>
            </AdminCard>
        </div>

        <!-- Direction du premier alignement -->
        <AdminDialog v-if="enableModal" :title="$t('admin.connectors.git.enableModal.title')"
            icon="bi bi-signpost-split-fill" size="lg" @close="enableModal = null">
            <p class="mb-0">{{ $t('admin.connectors.git.enableModal.intro') }}</p>
            <div class="adm-options" style="grid-template-columns: minmax(0, 1fr)">
                <label v-for="choice in ['merge', 'local', 'remote']" :key="choice" class="adm-option"
                    :class="{ 'is-active': enableModal.direction === choice }">
                    <input type="radio" name="GitDirection" :value="choice" v-model="enableModal.direction">
                    <i :class="DIRECTION_ICONS[choice]" aria-hidden="true"></i>
                    <span>
                        <strong>{{ $t(`admin.connectors.git.enableModal.${choice}`) }}</strong>
                        <small>{{ $t(`admin.connectors.git.enableModal.${choice}Help`) }}</small>
                    </span>
                </label>
            </div>
            <template #footer>
                <button type="button" class="adm-btn is-plain" @click="enableModal = null">
                    {{ $t('admin.connectors.git.actions.cancel') }}
                </button>
                <button type="button" class="adm-btn is-primary" :style="{ '--adm-c': TONES.ok }" :disabled="enabling"
                    @click="confirmEnable">
                    <span v-if="enabling" class="spinner-border" role="status"></span>
                    <i v-else class="bi bi-play-circle-fill"></i>{{ $t('admin.connectors.git.actions.enable') }}
                </button>
            </template>
        </AdminDialog>

        <!-- Désactivation -->
        <AdminDialog v-if="disableModal" :title="$t('admin.connectors.git.disableModal.title')" icon="bi bi-stop-circle"
            danger @close="disableModal = false">
            <p class="mb-0">{{ $t('admin.connectors.git.disableModal.body') }}</p>
            <template #footer>
                <button type="button" class="adm-btn is-plain" @click="disableModal = false">
                    {{ $t('admin.connectors.git.actions.cancel') }}
                </button>
                <button type="button" class="adm-btn is-danger" :disabled="disabling" @click="disable">
                    <span v-if="disabling" class="spinner-border" role="status"></span>
                    {{ $t('admin.connectors.git.actions.disable') }}
                </button>
            </template>
        </AdminDialog>

        <!-- Comparaison d'un conflit -->
        <AdminDialog v-if="conflictModal" :title="conflictModal.conflict.name" :subtitle="conflictSubtitle"
            icon="bi bi-arrow-left-right" :color="TONES.warn" size="xl" @close="conflictModal = null">
            <div v-for="name in fileNames(conflictModal)" :key="name" class="adm-diff">
                <div class="adm-diff-name">{{ name }}</div>
                <div class="adm-diff-sides">
                    <div>
                        <div class="adm-diff-label">
                            <i class="bi bi-hdd-fill" aria-hidden="true"></i>{{ $t('admin.connectors.git.conflicts.localVersion') }}
                        </div>
                        <pre v-if="conflictModal.local?.[name] !== undefined" class="adm-diff-body">{{ conflictModal.local[name] }}</pre>
                        <p v-else class="adm-none mb-0">{{ $t('admin.connectors.git.conflicts.deleted') }}</p>
                    </div>
                    <div>
                        <div class="adm-diff-label">
                            <i class="bi bi-git" aria-hidden="true"></i>{{ $t('admin.connectors.git.conflicts.remoteVersion') }}
                        </div>
                        <pre v-if="conflictModal.remote?.[name] !== undefined" class="adm-diff-body">{{ conflictModal.remote[name] }}</pre>
                        <p v-else class="adm-none mb-0">{{ $t('admin.connectors.git.conflicts.deleted') }}</p>
                    </div>
                </div>
            </div>
            <template #footer>
                <button type="button" class="adm-btn is-plain me-auto" @click="conflictModal = null">
                    {{ $t('admin.connectors.git.actions.close') }}
                </button>
                <button type="button" class="adm-btn is-soft" :style="{ '--adm-c': TONES.info }"
                    :disabled="Boolean(resolving)" @click="resolve(conflictModal.conflict, 'local')">
                    <span v-if="isResolving(conflictModal.conflict, 'local')" class="spinner-border" role="status"></span>
                    <i v-else class="bi bi-hdd-fill"></i>{{ $t('admin.connectors.git.actions.keepLocal') }}
                </button>
                <button type="button" class="adm-btn is-primary" :disabled="Boolean(resolving)"
                    @click="resolve(conflictModal.conflict, 'remote')">
                    <span v-if="isResolving(conflictModal.conflict, 'remote')" class="spinner-border" role="status"></span>
                    <i v-else class="bi bi-git"></i>{{ $t('admin.connectors.git.actions.keepRemote') }}
                </button>
            </template>
        </AdminDialog>
    </AdminPage>

    <!-- Liste des connecteurs -->
    <AdminPage v-else :title="$t('admin.connectors.header')" :subtitle="$t('admin.connectors.subtitle')"
        :icon="section.icon" :color="section.color">
        <template #side>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ activeCount }}/{{ CONNECTORS.length }}</span>
                <span class="adm-stat-label">{{ $t('admin.connectors.list.active') }}</span>
            </div>
        </template>

        <div v-if="!available" class="adm-banner is-warning">
            <i class="bi bi-key-fill" aria-hidden="true"></i>
            <span>{{ $t('admin.connectors.unavailable') }}</span>
        </div>

        <div v-if="error" class="adm-banner is-danger" role="alert">
            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i>
            <span>{{ error }}</span>
            <button type="button" class="btn-close" :aria-label="$t('global.close')" @click="error = ''"></button>
        </div>

        <div class="adm-tiles">
            <button v-for="connector in CONNECTORS" :key="connector.id" type="button" class="adm-tile"
                :style="{ '--adm-c': CONNECTOR_COLORS[connector.id] }" @click="openConnector(connector.id)">
                <span class="adm-tile-top">
                    <span class="adm-tile-icon"><i :class="connector.icon" aria-hidden="true"></i></span>
                    <span class="adm-pill" :style="{ '--adm-c': chips[connector.id].color }">
                        <i :class="chips[connector.id].icon" aria-hidden="true"></i>
                        {{ $t(chips[connector.id].labelKey, chips[connector.id].params) }}
                    </span>
                </span>
                <span>
                    <span class="adm-tile-title d-block">{{ $t(connector.titleKey) }}</span>
                    <span class="adm-tile-text d-block">{{ $t(connector.descriptionKey) }}</span>
                </span>
                <span class="adm-tile-foot">
                    <span class="adm-tile-target" :title="targets[connector.id]">
                        <template v-if="targets[connector.id]">
                            <i class="bi bi-link-45deg" aria-hidden="true"></i>{{ targets[connector.id] }}
                        </template>
                        <template v-else>{{ $t('admin.connectors.list.notConfigured') }}</template>
                    </span>
                    <span class="adm-tile-open">
                        {{ $t('admin.connectors.list.open') }} <i class="bi bi-arrow-right" aria-hidden="true"></i>
                    </span>
                </span>
            </button>
        </div>
    </AdminPage>
</template>
