<script setup>
// Connecteur GitLab : authentification des utilisateurs par OAuth2/OIDC. Le
// secret d'application n'est jamais renvoyé par le serveur, seule sa présence
// l'est : le champ reste donc vide et ne s'écrit que pour le remplacer.
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import AdminDialog from './ui/AdminDialog.vue';
import AdminSecret from './ui/AdminSecret.vue';
import AdminTip from './ui/AdminTip.vue';
import { CONNECTOR_COLORS, TONES } from './ui/tones.js';

const emit = defineEmits(['back']);

const apiUrl = inject('apiUrl');

const ACCESS_LEVELS = [0, 10, 20, 30, 40, 50];

const emptyForm = () => ({
    url: '',
    client_id: '',
    redirect_url: '',
    use_api: false,
    min_access_level: 0,
    auto_create: true,
    proxy: '',
    proxy_username: '',
});

const settings = ref(null);
const status = ref(null);
const form = ref(emptyForm());
const original = ref(null);
const clientSecret = ref('');
const clearSecret = ref(false);
const proxyPassword = ref('');
const clearProxyPassword = ref(false);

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

const secretDirty = computed(() =>
    clientSecret.value !== '' || clearSecret.value || proxyPassword.value !== '' || clearProxyPassword.value
);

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
        return { key: 'disabled', color: TONES.off, icon: 'bi bi-hourglass' };
    }
    if (!enabled.value) {
        return { key: 'disabled', color: TONES.off, icon: 'bi bi-pause-circle' };
    }
    if (status.value.last_error) {
        return { key: 'error', color: TONES.danger, icon: 'bi bi-x-octagon-fill' };
    }
    return { key: 'enabled', color: TONES.ok, icon: 'bi bi-check-circle-fill' };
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
    proxyPassword.value = '';
    clearProxyPassword.value = false;
}

function requestBody() {
    const credentials = {};
    if (clientSecret.value !== '') {
        credentials.client_secret = clientSecret.value;
    } else if (clearSecret.value) {
        credentials.client_secret = '';
    }
    if (proxyPassword.value !== '') {
        credentials.proxy_password = proxyPassword.value;
    } else if (clearProxyPassword.value) {
        credentials.proxy_password = '';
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
    <AdminPage :title="$t('admin.connectors.gitlab.cardTitle')" :subtitle="$t('admin.connectors.gitlab.cardDescription')"
        icon="bi bi-gitlab" :color="CONNECTOR_COLORS.gitlab" :back="$t('admin.connectors.header')"
        @back="emit('back')">
        <template #side>
            <span class="adm-pill" :style="{ '--adm-c': stateChip.color }">
                <i :class="stateChip.icon" aria-hidden="true"></i>
                {{ $t(`admin.connectors.gitlab.state.${stateChip.key}`) }}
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

        <div class="adm-grid is-wide-left">
            <!-- Configuration -->
            <AdminCard :title="$t('admin.connectors.gitlab.title')" :hint="$t('admin.connectors.gitlab.description')">
                <div v-if="loading" class="adm-skeleton" aria-hidden="true"></div>

                <form v-else class="adm-form" @submit.prevent>
                    <p class="adm-subtitle">{{ $t('admin.connectors.gitlab.form.groups.application') }}</p>
                    <div class="adm-field">
                        <label class="adm-label" for="GitlabUrl">{{ $t('admin.connectors.gitlab.form.url') }}</label>
                        <input id="GitlabUrl" type="url" class="adm-input" v-model="form.url"
                            :placeholder="$t('admin.connectors.gitlab.form.urlPlaceholder')">
                    </div>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <div class="adm-with-tip">
                                <label class="adm-label" for="GitlabClientId">{{ $t('admin.connectors.gitlab.form.clientId') }}</label>
                                <AdminTip :text="$t('admin.connectors.gitlab.form.clientIdHelp')" />
                            </div>
                            <input id="GitlabClientId" type="text" class="adm-input" v-model="form.client_id"
                                autocomplete="off">
                        </div>
                        <AdminSecret id="GitlabClientSecret" :label="$t('admin.connectors.gitlab.form.clientSecret')"
                            v-model="clientSecret" v-model:clear="clearSecret"
                            :is-set="Boolean(settings?.has_client_secret)" />
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.proxy.title') }}</p>
                    <div class="adm-field">
                        <div class="adm-with-tip">
                            <label class="adm-label" for="GitlabProxy">{{ $t('admin.connectors.proxy.url') }}</label>
                            <AdminTip :text="$t('admin.connectors.proxy.urlHelp')" />
                        </div>
                        <input id="GitlabProxy" type="url" class="adm-input" v-model="form.proxy"
                            :placeholder="$t('admin.connectors.proxy.urlPlaceholder')" autocomplete="off">
                    </div>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <div class="adm-with-tip">
                                <label class="adm-label" for="GitlabProxyUsername">{{ $t('admin.connectors.proxy.username') }}</label>
                                <AdminTip :text="$t('admin.connectors.proxy.usernameHelp')" />
                            </div>
                            <input id="GitlabProxyUsername" type="text" class="adm-input" v-model="form.proxy_username"
                                autocomplete="off">
                        </div>
                        <AdminSecret id="GitlabProxyPassword" :label="$t('admin.connectors.proxy.password')"
                            v-model="proxyPassword" v-model:clear="clearProxyPassword"
                            :is-set="Boolean(settings?.has_proxy_password)" />
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.gitlab.form.groups.callback') }}</p>
                    <div class="adm-field">
                        <div class="adm-with-tip">
                            <label class="adm-label" for="GitlabCallback">{{ $t('admin.connectors.gitlab.form.callback') }}</label>
                            <AdminTip :text="$t('admin.connectors.gitlab.form.callbackHelp')" />
                        </div>
                        <div class="adm-input-group">
                            <input id="GitlabCallback" type="text" class="adm-input adm-mono" :value="callbackUrl"
                                readonly>
                            <button type="button" class="adm-btn is-plain" @click="copyCallbackUrl">
                                <i :class="notice === 'copied' ? 'bi bi-clipboard-check' : 'bi bi-clipboard'"></i>
                                {{ notice === 'copied' ? $t('global.copied') : $t('global.copy') }}
                            </button>
                        </div>
                    </div>
                    <div class="adm-field">
                        <div class="adm-with-tip">
                            <label class="adm-label" for="GitlabRedirect">{{ $t('admin.connectors.gitlab.form.redirectUrl') }}</label>
                            <AdminTip :text="$t('admin.connectors.gitlab.form.redirectUrlHelp')" />
                        </div>
                        <input id="GitlabRedirect" type="url" class="adm-input" v-model="form.redirect_url"
                            :placeholder="$t('admin.connectors.gitlab.form.redirectUrlPlaceholder')">
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.gitlab.form.groups.groups') }}</p>
                    <div class="adm-field">
                        <!-- Le (?) reste hors du <label> : un clic dessus ne bascule pas l'interrupteur. -->
                        <div class="adm-with-tip">
                            <label class="adm-switch">
                                <input type="checkbox" role="switch" v-model="form.use_api">
                                <span class="adm-switch-track"></span>
                                <span class="adm-switch-label">{{ $t('admin.connectors.gitlab.form.useApi') }}</span>
                            </label>
                            <AdminTip :text="$t('admin.connectors.gitlab.form.useApiHelp')" />
                        </div>
                    </div>
                    <div class="adm-field">
                        <div class="adm-with-tip">
                            <label class="adm-label" for="GitlabLevel">{{ $t('admin.connectors.gitlab.form.minAccessLevel') }}</label>
                            <AdminTip v-if="!form.use_api" :text="$t('admin.connectors.gitlab.form.minAccessLevelClaims')" />
                        </div>
                        <select id="GitlabLevel" class="adm-input" v-model="form.min_access_level">
                            <option v-for="level in ACCESS_LEVELS" :key="level" :value="level">
                                {{ $t(`admin.connectors.gitlab.levels.${level}`) }}
                            </option>
                        </select>
                    </div>

                    <div class="adm-field">
                        <!-- Le (?) reste hors du <label> : un clic dessus ne bascule pas l'interrupteur. -->
                        <div class="adm-with-tip">
                            <label class="adm-switch">
                                <input type="checkbox" role="switch" v-model="form.auto_create">
                                <span class="adm-switch-track"></span>
                                <span class="adm-switch-label">{{ $t('admin.connectors.gitlab.form.autoCreate') }}</span>
                            </label>
                            <AdminTip :text="$t('admin.connectors.gitlab.form.autoCreateHelp')" />
                        </div>
                    </div>

                    <p class="adm-note" :style="{ '--adm-c': TONES.info }">
                        <i class="bi bi-info-circle-fill" aria-hidden="true"></i>
                        <span>{{ $t('admin.connectors.gitlab.form.scopes', { scopes: form.use_api ? 'openid profile email read_api' : 'openid profile email' }) }}</span>
                    </p>

                    <p v-if="testResult" class="adm-note"
                        :style="{ '--adm-c': testResult.reachable ? TONES.ok : TONES.danger }">
                        <template v-if="testResult.reachable">
                            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>
                            <span>
                                {{ $t('admin.connectors.gitlab.test.ok') }}
                                <template v-if="testResult.issuer">({{ testResult.issuer }})</template>
                            </span>
                        </template>
                        <template v-else>
                            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i><span>{{ testResult.error }}</span>
                        </template>
                    </p>
                </form>

                <template v-if="!loading" #foot>
                    <span v-if="notice === 'saved'" class="adm-inline-status">
                        <i class="bi bi-check2"></i>{{ $t('admin.connectors.gitlab.saved') }}
                    </span>
                    <button type="button" class="adm-btn is-plain" :disabled="testing || !form.url"
                        @click="testConnection">
                        <span v-if="testing" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-wifi"></i>{{ $t('admin.connectors.gitlab.actions.test') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" :disabled="saving || !available || !dirty"
                        @click="saveSettings">
                        <span v-if="saving" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-check-lg"></i>{{ $t('admin.connectors.gitlab.actions.save') }}
                    </button>
                </template>
            </AdminCard>

            <!-- État -->
            <AdminCard :title="$t('admin.connectors.gitlab.status.title')">
                <div class="adm-form">
                    <dl class="adm-facts">
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.gitlab.status.mappedGroups') }}</dt>
                            <dd>{{ status?.mapped_groups ?? 0 }}</dd>
                        </div>
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.gitlab.status.lastLogin') }}</dt>
                            <dd>
                                <template v-if="status?.last_login_at">
                                    {{ status.last_login }}
                                    <small>{{ formatDate(status.last_login_at) }}</small>
                                </template>
                                <template v-else>{{ $t('admin.connectors.gitlab.status.never') }}</template>
                            </dd>
                        </div>
                        <div v-if="status?.last_error" class="adm-fact is-danger">
                            <dt>{{ $t('admin.connectors.gitlab.status.lastError') }}</dt>
                            <dd>
                                {{ status.last_error }}
                                <small v-if="status.last_error_at">{{ formatDate(status.last_error_at) }}</small>
                            </dd>
                        </div>
                    </dl>

                    <p class="adm-note">
                        <i class="bi bi-diagram-3-fill" aria-hidden="true"></i>
                        <span>
                            {{ $t('admin.connectors.gitlab.status.mappingHint') }}
                            <RouterLink :to="{ name: 'admin', params: { page: 'groups' } }" class="adm-link">
                                {{ $t('admin.groups.header') }}
                            </RouterLink>
                        </span>
                    </p>

                    <p v-if="!enabled && dirty" class="adm-help">{{ $t('admin.connectors.gitlab.status.saveFirst') }}</p>
                </div>

                <template #foot>
                    <button v-if="!enabled" type="button" class="adm-btn is-primary" :style="{ '--adm-c': TONES.ok }"
                        :disabled="enabling || !canEnable" @click="enable">
                        <span v-if="enabling" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-play-circle-fill"></i>{{ $t('admin.connectors.gitlab.actions.enable') }}
                    </button>
                    <button v-else type="button" class="adm-btn is-plain" :disabled="disabling"
                        @click="disableModal = true">
                        <i class="bi bi-stop-circle"></i>{{ $t('admin.connectors.gitlab.actions.disable') }}
                    </button>
                </template>
            </AdminCard>
        </div>

        <AdminDialog v-if="disableModal" :title="$t('admin.connectors.gitlab.disableModal.title')"
            icon="bi bi-stop-circle" danger @close="disableModal = false">
            <p class="mb-0">{{ $t('admin.connectors.gitlab.disableModal.intro') }}</p>
            <template #footer>
                <button type="button" class="adm-btn is-plain" @click="disableModal = false">
                    {{ $t('admin.connectors.gitlab.actions.cancel') }}
                </button>
                <button type="button" class="adm-btn is-danger" :disabled="disabling" @click="disable">
                    <span v-if="disabling" class="spinner-border" role="status"></span>
                    {{ $t('admin.connectors.gitlab.actions.disable') }}
                </button>
            </template>
        </AdminDialog>
    </AdminPage>
</template>
