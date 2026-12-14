<script setup>
// Connecteur GitLab : authentification des utilisateurs par OAuth2/OIDC. Le
// secret d'application n'est jamais renvoyé par le serveur, seule sa présence
// l'est : le champ reste donc vide et ne s'écrit que pour le remplacer.
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
import axios from 'axios';

const emit = defineEmits(['back']);

const apiUrl = inject('apiUrl');

const ACCESS_LEVELS = [0, 10, 20, 30, 40, 50];

const emptyForm = () => ({
    url: '',
    client_id: '',
    redirect_url: '',
    use_api: false,
    min_access_level: 0,
});

const settings = ref(null);
const status = ref(null);
const form = ref(emptyForm());
const original = ref(null);
const clientSecret = ref('');
const clearSecret = ref(false);

const loading = ref(true);
const saving = ref(false);
const testing = ref(false);
const enabling = ref(false);
const disabling = ref(false);
const error = ref('');
const notice = ref('');
const testResult = ref(null);
const disableModal = ref(false);

let statusTimer = null;

const available = computed(() => status.value?.available !== false);
const enabled = computed(() => Boolean(status.value?.enabled));
const configured = computed(() => Boolean(status.value?.configured));
const hasSecret = computed(() => Boolean(settings.value?.has_client_secret) && !clearSecret.value);

// L'adresse de retour à déclarer côté GitLab. Vide dans la configuration, le
// serveur la déduit de la requête : c'est celle-ci.
const callbackUrl = computed(() =>
    form.value.redirect_url || `${window.location.origin}${window.location.pathname}api/auth/gitlab/callback`
);

const secretDirty = computed(() => clientSecret.value !== '' || clearSecret.value);

const formDirty = computed(() => {
    if (!original.value) {
        return false;
    }
    return Object.keys(form.value).some((key) => `${form.value[key]}` !== `${original.value[key]}`);
});

const dirty = computed(() => formDirty.value || secretDirty.value);

const canEnable = computed(() => configured.value && hasSecret.value && !dirty.value);

const stateChip = computed(() => {
    if (!status.value) {
        return { key: 'disabled', classes: 'text-bg-secondary', icon: 'bi bi-hourglass' };
    }
    if (!enabled.value) {
        return { key: 'disabled', classes: 'text-bg-secondary', icon: 'bi bi-pause-circle' };
    }
    if (status.value.last_error) {
        return { key: 'error', classes: 'text-bg-danger', icon: 'bi bi-x-octagon-fill' };
    }
    return { key: 'enabled', classes: 'text-bg-success', icon: 'bi bi-check-circle-fill' };
});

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
    clientSecret.value = '';
    clearSecret.value = false;
}

function requestBody() {
    const credentials = {};
    if (clientSecret.value !== '') {
        credentials.client_secret = clientSecret.value;
    } else if (clearSecret.value) {
        credentials.client_secret = '';
    }
    return {
        config: { ...form.value, min_access_level: Number(form.value.min_access_level) || 0 },
        credentials,
    };
}

async function fetchAll() {
    loading.value = true;
    try {
        const response = await axios.get(`${apiUrl}/connector/gitlab`);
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
        const response = await axios.get(`${apiUrl}/connector/gitlab`);
        status.value = response.data.status;
    } catch (requestError) {
        console.error('Failed to refresh gitlab connector status', requestError);
    }
}

async function saveSettings() {
    saving.value = true;
    error.value = '';
    notice.value = '';
    try {
        const response = await axios.put(`${apiUrl}/connector/gitlab`, requestBody());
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
        const response = await axios.post(`${apiUrl}/connector/gitlab/test`, requestBody());
        testResult.value = response.data;
    } catch (requestError) {
        testResult.value = { reachable: false, error: messageFrom(requestError, 'Test impossible') };
    } finally {
        testing.value = false;
    }
}

async function enable() {
    enabling.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/gitlab/enable`);
        status.value = response.data;
        await fetchAll();
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Activation impossible');
        await fetchStatus();
    } finally {
        enabling.value = false;
    }
}

async function disable() {
    disabling.value = true;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/gitlab/disable`);
        status.value = response.data;
        disableModal.value = false;
        await fetchAll();
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Désactivation impossible');
    } finally {
        disabling.value = false;
    }
}

async function copyCallbackUrl() {
    try {
        await navigator.clipboard.writeText(callbackUrl.value);
        notice.value = 'copied';
    } catch (copyError) {
        console.error('Clipboard unavailable', copyError);
    }
}

function formatDate(value) {
    if (!value) {
        return null;
    }
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

onMounted(async () => {
    await fetchAll();
    statusTimer = window.setInterval(fetchStatus, 10000);
});

onBeforeUnmount(() => {
    if (statusTimer) {
        window.clearInterval(statusTimer);
    }
});
</script>

<template>
    <div class="d-flex flex-column gap-3 gap-xxl-4">
        <header class="card admin-connectors-hero shadow-sm">
            <div class="card-body d-flex flex-column flex-lg-row align-items-lg-center gap-3">
                <div class="admin-connectors-hero-icon">
                    <i class="bi bi-gitlab"></i>
                </div>
                <div class="flex-grow-1">
                    <p class="admin-connectors-kicker mb-1">
                        <a href="#" class="admin-connectors-back" @click.prevent="emit('back')">
                            <i class="bi bi-arrow-left me-1"></i>{{ $t('admin.connectors.header') }}
                        </a>
                    </p>
                    <h4 class="mb-1">{{ $t('admin.connectors.gitlab.cardTitle') }}</h4>
                    <p class="mb-0 text-secondary">{{ $t('admin.connectors.gitlab.cardDescription') }}</p>
                </div>
                <span class="badge rounded-pill admin-connectors-state-chip" :class="stateChip.classes">
                    <i :class="stateChip.icon" class="me-1"></i>
                    {{ $t(`admin.connectors.gitlab.state.${stateChip.key}`) }}
                </span>
            </div>
        </header>

        <div v-if="!available" class="alert alert-warning d-flex align-items-center gap-2 mb-0">
            <i class="bi bi-key-fill"></i>
            <span>{{ $t('admin.connectors.unavailable') }}</span>
        </div>

        <div v-if="error" class="alert alert-danger d-flex align-items-start gap-2 mb-0">
            <i class="bi bi-x-octagon-fill mt-1"></i>
            <span class="flex-grow-1">{{ error }}</span>
            <button type="button" class="btn-close" aria-label="Close" @click="error = ''"></button>
        </div>

        <div class="row g-3 g-xxl-4">
            <!-- Configuration -->
            <div class="col-12 col-xl-7">
                <article class="card admin-connectors-panel shadow-sm h-100">
                    <div class="card-body p-4 d-flex flex-column gap-3">
                        <div class="d-flex align-items-center gap-2">
                            <i class="bi bi-gitlab fs-4"></i>
                            <h5 class="admin-connectors-panel-title mb-0">{{ $t('admin.connectors.gitlab.title') }}</h5>
                        </div>
                        <p class="text-secondary small mb-0">{{ $t('admin.connectors.gitlab.description') }}</p>

                        <div v-if="loading" class="d-flex align-items-center gap-2 text-secondary">
                            <span class="spinner-border spinner-border-sm" role="status"></span>
                            <span>…</span>
                        </div>

                        <template v-else>
                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.url') }}</label>
                                <input type="url" class="form-control" v-model="form.url"
                                    :placeholder="$t('admin.connectors.gitlab.form.urlPlaceholder')">
                            </div>

                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.clientId') }}</label>
                                <input type="text" class="form-control" v-model="form.client_id">
                                <div class="form-text">{{ $t('admin.connectors.gitlab.form.clientIdHelp') }}</div>
                            </div>

                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.clientSecret') }}</label>
                                <div class="d-flex align-items-center gap-2">
                                    <input type="password" class="form-control" v-model="clientSecret"
                                        autocomplete="new-password"
                                        :placeholder="settings?.has_client_secret ? $t('admin.connectors.gitlab.form.unchanged') : ''"
                                        :disabled="clearSecret">
                                    <span class="badge rounded-pill"
                                        :class="settings?.has_client_secret ? 'text-bg-success' : 'text-bg-secondary'">
                                        {{ settings?.has_client_secret ? $t('admin.connectors.gitlab.form.set') : $t('admin.connectors.gitlab.form.notSet') }}
                                    </span>
                                </div>
                                <div v-if="settings?.has_client_secret" class="form-check mt-2">
                                    <input class="form-check-input" type="checkbox" id="gitlabClearSecret"
                                        v-model="clearSecret">
                                    <label class="form-check-label small" for="gitlabClearSecret">
                                        {{ $t('admin.connectors.gitlab.form.clear') }}
                                    </label>
                                </div>
                            </div>

                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.callback') }}</label>
                                <div class="input-group">
                                    <input type="text" class="form-control" :value="callbackUrl" readonly>
                                    <button type="button" class="btn btn-outline-secondary" @click="copyCallbackUrl">
                                        <i class="bi bi-clipboard"></i>
                                    </button>
                                </div>
                                <div class="form-text">{{ $t('admin.connectors.gitlab.form.callbackHelp') }}</div>
                            </div>

                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.redirectUrl') }}</label>
                                <input type="url" class="form-control" v-model="form.redirect_url"
                                    :placeholder="$t('admin.connectors.gitlab.form.redirectUrlPlaceholder')">
                                <div class="form-text">{{ $t('admin.connectors.gitlab.form.redirectUrlHelp') }}</div>
                            </div>

                            <div class="form-check">
                                <input class="form-check-input" type="checkbox" id="gitlabUseApi"
                                    v-model="form.use_api">
                                <label class="form-check-label" for="gitlabUseApi">
                                    {{ $t('admin.connectors.gitlab.form.useApi') }}
                                </label>
                                <div class="form-text">{{ $t('admin.connectors.gitlab.form.useApiHelp') }}</div>
                            </div>

                            <div>
                                <label class="form-label">{{ $t('admin.connectors.gitlab.form.minAccessLevel') }}</label>
                                <select class="form-select" v-model="form.min_access_level">
                                    <option v-for="level in ACCESS_LEVELS" :key="level" :value="level">
                                        {{ $t(`admin.connectors.gitlab.levels.${level}`) }}
                                    </option>
                                </select>
                                <div v-if="!form.use_api" class="form-text">
                                    {{ $t('admin.connectors.gitlab.form.minAccessLevelClaims') }}
                                </div>
                            </div>

                            <div class="alert alert-info d-flex align-items-start gap-2 mb-0">
                                <i class="bi bi-info-circle mt-1"></i>
                                <span>{{ $t('admin.connectors.gitlab.form.scopes', { scopes: form.use_api ? 'openid profile email read_api' : 'openid profile email' }) }}</span>
                            </div>

                            <div class="d-flex flex-wrap gap-2">
                                <button type="button" class="btn btn-outline-secondary" :disabled="testing || !form.url"
                                    @click="testConnection">
                                    <span v-if="testing" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                    <i v-else class="bi bi-plug me-1"></i>{{ $t('admin.connectors.gitlab.actions.test') }}
                                </button>
                                <button type="button" class="btn btn-primary" :disabled="saving || !available"
                                    @click="saveSettings">
                                    <span v-if="saving" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                    <i v-else class="bi bi-save me-1"></i>{{ $t('admin.connectors.gitlab.actions.save') }}
                                </button>
                            </div>

                            <div v-if="notice" class="alert alert-success mb-0 py-2">
                                {{ $t(`admin.connectors.gitlab.${notice}`) }}
                            </div>

                            <div v-if="testResult" class="alert mb-0 py-2"
                                :class="testResult.reachable ? 'alert-success' : 'alert-danger'">
                                <template v-if="testResult.reachable">
                                    <i class="bi bi-check-circle-fill me-1"></i>
                                    {{ $t('admin.connectors.gitlab.test.ok') }}
                                    <span v-if="testResult.issuer" class="small text-secondary">({{ testResult.issuer }})</span>
                                </template>
                                <template v-else>
                                    <i class="bi bi-x-octagon-fill me-1"></i>{{ testResult.error }}
                                </template>
                            </div>
                        </template>
                    </div>
                </article>
            </div>

            <!-- État -->
            <div class="col-12 col-xl-5">
                <article class="card admin-connectors-panel shadow-sm h-100">
                    <div class="card-body p-4 d-flex flex-column gap-3">
                        <h5 class="admin-connectors-panel-title mb-0">{{ $t('admin.connectors.gitlab.status.title') }}</h5>

                        <dl class="row mb-0 small">
                            <dt class="col-6 text-secondary">{{ $t('admin.connectors.gitlab.status.mappedGroups') }}</dt>
                            <dd class="col-6 mb-2">{{ status?.mapped_groups ?? 0 }}</dd>
                            <dt class="col-6 text-secondary">{{ $t('admin.connectors.gitlab.status.lastLogin') }}</dt>
                            <dd class="col-6 mb-2">
                                <template v-if="status?.last_login_at">
                                    {{ status.last_login }} — {{ formatDate(status.last_login_at) }}
                                </template>
                                <template v-else>{{ $t('admin.connectors.gitlab.status.never') }}</template>
                            </dd>
                            <template v-if="status?.last_error">
                                <dt class="col-6 text-secondary">{{ $t('admin.connectors.gitlab.status.lastError') }}</dt>
                                <dd class="col-6 mb-2 text-danger">
                                    {{ status.last_error }}
                                    <span v-if="status.last_error_at" class="text-secondary">({{ formatDate(status.last_error_at) }})</span>
                                </dd>
                            </template>
                        </dl>

                        <div class="alert alert-secondary small mb-0">
                            <i class="bi bi-diagram-3 me-1"></i>
                            {{ $t('admin.connectors.gitlab.status.mappingHint') }}
                            <router-link :to="{ name: 'admin', params: { page: 'groups' } }">
                                {{ $t('admin.groups.header') }}
                            </router-link>
                        </div>

                        <div class="mt-auto d-flex flex-wrap gap-2">
                            <button v-if="!enabled" type="button" class="btn btn-success"
                                :disabled="enabling || !canEnable" @click="enable">
                                <span v-if="enabling" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                <i v-else class="bi bi-play-fill me-1"></i>{{ $t('admin.connectors.gitlab.actions.enable') }}
                            </button>
                            <button v-else type="button" class="btn btn-outline-danger" :disabled="disabling"
                                @click="disableModal = true">
                                <i class="bi bi-stop-fill me-1"></i>{{ $t('admin.connectors.gitlab.actions.disable') }}
                            </button>
                        </div>
                        <p v-if="!enabled && dirty" class="small text-secondary mb-0">
                            {{ $t('admin.connectors.gitlab.status.saveFirst') }}
                        </p>
                    </div>
                </article>
            </div>
        </div>

        <div v-if="disableModal" class="modal fade show d-block" tabindex="-1" style="z-index: 1050;">
            <div class="modal-dialog modal-dialog-centered">
                <div class="modal-content">
                    <div class="modal-header">
                        <h5 class="modal-title">{{ $t('admin.connectors.gitlab.disableModal.title') }}</h5>
                        <button type="button" class="btn-close" @click="disableModal = false"></button>
                    </div>
                    <div class="modal-body">
                        <p class="mb-0">{{ $t('admin.connectors.gitlab.disableModal.intro') }}</p>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-secondary" @click="disableModal = false">
                            {{ $t('admin.connectors.gitlab.actions.cancel') }}
                        </button>
                        <button type="button" class="btn btn-danger" :disabled="disabling" @click="disable">
                            <span v-if="disabling" class="spinner-border spinner-border-sm me-1" role="status"></span>
                            {{ $t('admin.connectors.gitlab.actions.disable') }}
                        </button>
                    </div>
                </div>
            </div>
        </div>

        <div v-if="disableModal" class="modal-backdrop fade show" style="z-index: 1040;"></div>
    </div>
</template>
