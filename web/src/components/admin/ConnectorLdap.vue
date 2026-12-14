<script setup>
// Connecteur LDAP : authentification des comptes de type « ldap » auprès d'un
// annuaire. La configuration reste portée par les paramètres `ldap_*` de
// l'instance ; cet écran n'en est que le formulaire.
import { computed, inject, onMounted, ref } from 'vue';
import axios from 'axios';

const emit = defineEmits(['back']);

const apiUrl = inject('apiUrl');

// Champ du formulaire → nom du paramètre. `ldap` (l'activation) est à part :
// il ne s'écrit que par les boutons Activer / Désactiver.
const FIELDS = {
    host: 'ldap_host',
    port: 'ldap_port',
    ssl: 'ldap_ssl',
    skip_verify: 'ldap_skip_verify',
    base_dn: 'ldap_base_dn',
    filter: 'ldap_filter',
    user: 'ldap_user',
    password: 'ldap_password',
};
const BOOLEANS = ['ssl', 'skip_verify'];

const form = ref(null);
const original = ref(null);
const enabled = ref(false);

const loading = ref(true);
const saving = ref(false);
const toggling = ref(false);
const testing = ref(false);
const testResult = ref(null);
const error = ref('');
const notice = ref('');

const dirty = computed(() => {
    if (!form.value || !original.value) {
        return false;
    }
    return Object.keys(FIELDS).some((key) => `${form.value[key]}` !== `${original.value[key]}`);
});

// Sans serveur ni base de recherche, aucune connexion ne peut aboutir.
const configured = computed(() => Boolean(original.value?.host && original.value?.base_dn));
const canEnable = computed(() => configured.value && !dirty.value);

const address = computed(() => {
    if (!original.value?.host) {
        return '';
    }
    const protocol = original.value.ssl ? 'ldaps' : 'ldap';
    return `${protocol}://${original.value.host}:${original.value.port}`;
});

const stateChip = computed(() => (enabled.value
    ? { key: 'enabled', classes: 'text-bg-success', icon: 'bi bi-check-circle-fill' }
    : { key: 'disabled', classes: 'text-bg-secondary', icon: 'bi bi-pause-circle' }));

function isTrue(value) {
    return value === true || value === 'true';
}

function messageFrom(requestError, fallback) {
    return requestError?.response?.data?.error || requestError?.message || fallback;
}

function applyParameters(parameters) {
    const values = {};
    for (const [key, name] of Object.entries(FIELDS)) {
        values[key] = BOOLEANS.includes(key) ? isTrue(parameters[name]) : (parameters[name] ?? '');
    }
    form.value = values;
    original.value = { ...values };
    enabled.value = isTrue(parameters.ldap);
}

function putParameter(name, value) {
    return axios.put(`${apiUrl}/parameter/${name}`, { Name: name, Value: `${value}` });
}

async function fetchAll() {
    loading.value = true;
    try {
        const response = await axios.get(`${apiUrl}/parameters/admin`);
        applyParameters(response.data || {});
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Impossible de charger le connecteur');
    } finally {
        loading.value = false;
    }
}

async function saveSettings() {
    saving.value = true;
    error.value = '';
    notice.value = '';
    try {
        const changed = Object.keys(FIELDS).filter((key) => `${form.value[key]}` !== `${original.value[key]}`);
        await Promise.all(changed.map((key) => putParameter(FIELDS[key], form.value[key])));
        original.value = { ...form.value };
        notice.value = 'saved';
    } catch (requestError) {
        error.value = messageFrom(requestError, 'Enregistrement impossible');
    } finally {
        saving.value = false;
    }
}

// Le test porte sur le formulaire tel qu'il est affiché, enregistré ou non.
async function testConnection() {
    testing.value = true;
    testResult.value = null;
    error.value = '';
    try {
        const response = await axios.post(`${apiUrl}/connector/ldap/test`, { ...form.value, port: `${form.value.port}` });
        testResult.value = response.data;
    } catch (requestError) {
        testResult.value = { reachable: false, error: messageFrom(requestError, 'Test impossible') };
    } finally {
        testing.value = false;
    }
}

async function setEnabled(value) {
    toggling.value = true;
    error.value = '';
    notice.value = '';
    try {
        await putParameter('ldap', value);
        enabled.value = value;
    } catch (requestError) {
        error.value = messageFrom(requestError, value ? 'Activation impossible' : 'Désactivation impossible');
    } finally {
        toggling.value = false;
    }
}

onMounted(fetchAll);
</script>

<template>
    <div class="d-flex flex-column gap-3 gap-xxl-4">
        <header class="card admin-connectors-hero shadow-sm">
            <div class="card-body d-flex flex-column flex-lg-row align-items-lg-center gap-3">
                <div class="admin-connectors-hero-icon">
                    <i class="bi bi-diagram-3"></i>
                </div>
                <div class="flex-grow-1">
                    <p class="admin-connectors-kicker mb-1">
                        <a href="#" class="admin-connectors-back" @click.prevent="emit('back')">
                            <i class="bi bi-arrow-left me-1"></i>{{ $t('admin.connectors.header') }}
                        </a>
                    </p>
                    <h4 class="mb-1">{{ $t('admin.connectors.ldap.cardTitle') }}</h4>
                    <p class="mb-0 text-secondary">{{ $t('admin.connectors.ldap.cardDescription') }}</p>
                </div>
                <span class="badge rounded-pill admin-connectors-state-chip" :class="stateChip.classes">
                    <i :class="stateChip.icon" class="me-1"></i>
                    {{ $t(`admin.connectors.ldap.state.${stateChip.key}`) }}
                </span>
            </div>
        </header>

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
                            <i class="bi bi-diagram-3 fs-4"></i>
                            <h5 class="admin-connectors-panel-title mb-0">{{ $t('admin.connectors.ldap.title') }}</h5>
                        </div>
                        <p class="text-secondary small mb-0">{{ $t('admin.connectors.ldap.description') }}</p>

                        <div v-if="loading || !form" class="d-flex align-items-center gap-2 text-secondary">
                            <span class="spinner-border spinner-border-sm" role="status"></span>
                            <span>…</span>
                        </div>

                        <template v-else>
                            <div class="row g-3">
                                <div class="col-12 col-md-8">
                                    <label class="form-label" for="ldap-host">{{ $t('admin.connectors.ldap.form.server') }}</label>
                                    <input id="ldap-host" type="text" class="form-control" v-model="form.host"
                                        placeholder="ldap.example.com">
                                </div>
                                <div class="col-12 col-md-4">
                                    <label class="form-label" for="ldap-port">{{ $t('admin.connectors.ldap.form.port') }}</label>
                                    <input id="ldap-port" type="number" class="form-control" placeholder="389 / 636" min="0"
                                        v-model="form.port">
                                </div>

                                <div class="col-12 col-md-6">
                                    <div class="form-check form-switch">
                                        <input class="form-check-input" type="checkbox" id="ldap-ssl" v-model="form.ssl">
                                        <label class="form-check-label" for="ldap-ssl">{{ $t('admin.connectors.ldap.form.ssl') }}</label>
                                    </div>
                                </div>
                                <div class="col-12 col-md-6">
                                    <div class="form-check form-switch">
                                        <input class="form-check-input" type="checkbox" id="ldap-skip-verify"
                                            v-model="form.skip_verify">
                                        <label class="form-check-label" for="ldap-skip-verify">
                                            {{ $t('admin.connectors.ldap.form.skipverify') }}
                                        </label>
                                    </div>
                                </div>

                                <div class="col-12 col-md-7">
                                    <label class="form-label" for="ldap-base-dn">{{ $t('admin.connectors.ldap.form.basedn') }}</label>
                                    <input id="ldap-base-dn" type="text" class="form-control" v-model="form.base_dn"
                                        placeholder="dc=example,dc=com">
                                </div>
                                <div class="col-12 col-md-5">
                                    <label class="form-label" for="ldap-filter">{{ $t('admin.connectors.ldap.form.login') }}</label>
                                    <input id="ldap-filter" type="text" class="form-control" v-model="form.filter"
                                        placeholder="uid, samaccountname, mail, ...">
                                </div>

                                <div class="col-12 col-md-6">
                                    <label class="form-label" for="ldap-user">{{ $t('admin.connectors.ldap.form.user') }}</label>
                                    <input id="ldap-user" type="text" class="form-control" v-model="form.user"
                                        autocomplete="off">
                                </div>
                                <div class="col-12 col-md-6">
                                    <label class="form-label" for="ldap-password">{{ $t('admin.connectors.ldap.form.password') }}</label>
                                    <input id="ldap-password" type="password" class="form-control" v-model="form.password"
                                        autocomplete="new-password">
                                </div>
                                <div class="col-12">
                                    <div class="form-text mt-0">{{ $t('admin.connectors.ldap.form.bindHelp') }}</div>
                                </div>
                            </div>

                            <div v-if="testResult" class="alert mb-0 py-2 px-3 small"
                                :class="testResult.reachable ? (testResult.base_dn_found ? 'alert-success' : 'alert-warning') : 'alert-danger'">
                                <template v-if="!testResult.reachable">
                                    <i class="bi bi-x-octagon-fill me-1"></i>{{ testResult.error }}
                                </template>
                                <template v-else-if="testResult.base_dn_found">
                                    <i class="bi bi-check-circle-fill me-1"></i>{{ $t('admin.connectors.ldap.test.ok') }}
                                    — {{ testResult.anonymous ? $t('admin.connectors.ldap.test.anonymous') : $t('admin.connectors.ldap.test.bound') }}
                                    <span class="text-secondary">({{ testResult.address }})</span>
                                </template>
                                <template v-else>
                                    <i class="bi bi-exclamation-triangle-fill me-1"></i>{{ $t('admin.connectors.ldap.test.reachable') }}
                                    — {{ testResult.error }}
                                </template>
                            </div>

                            <div class="d-flex flex-wrap align-items-center gap-2 mt-auto">
                                <button type="button" class="btn btn-outline-secondary" :disabled="testing || !form.host"
                                    @click="testConnection">
                                    <span v-if="testing" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                    <i v-else class="bi bi-wifi me-1"></i>{{ $t('admin.connectors.ldap.actions.test') }}
                                </button>
                                <button type="button" class="btn btn-primary" :disabled="saving || !dirty" @click="saveSettings">
                                    <span v-if="saving" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                    <i v-else class="bi bi-save me-1"></i>{{ $t('admin.connectors.ldap.actions.save') }}
                                </button>
                                <span v-if="notice === 'saved'" class="small text-success">
                                    <i class="bi bi-check2 me-1"></i>{{ $t('admin.connectors.ldap.saved') }}
                                </span>
                            </div>
                        </template>
                    </div>
                </article>
            </div>

            <!-- État -->
            <div class="col-12 col-xl-5">
                <article class="card admin-connectors-panel shadow-sm h-100">
                    <div class="card-body p-4 d-flex flex-column gap-3">
                        <h5 class="admin-connectors-panel-title mb-0">{{ $t('admin.connectors.ldap.status.title') }}</h5>

                        <dl class="row mb-0 small">
                            <dt class="col-5 text-secondary">{{ $t('admin.connectors.ldap.status.directory') }}</dt>
                            <dd class="col-7 mb-2">
                                <code v-if="address">{{ address }}</code>
                                <template v-else>{{ $t('admin.connectors.list.notConfigured') }}</template>
                            </dd>
                            <dt class="col-5 text-secondary">{{ $t('admin.connectors.ldap.status.bind') }}</dt>
                            <dd class="col-7 mb-2">
                                {{ original?.user || $t('admin.connectors.ldap.status.anonymous') }}
                            </dd>
                        </dl>

                        <div class="alert alert-secondary small mb-0">
                            <i class="bi bi-people me-1"></i>
                            {{ $t('admin.connectors.ldap.status.usersHint') }}
                            <router-link :to="{ name: 'admin', params: { page: 'users' } }">
                                {{ $t('admin.users.header') }}
                            </router-link>
                        </div>

                        <div class="mt-auto d-flex flex-wrap gap-2">
                            <button v-if="!enabled" type="button" class="btn btn-success"
                                :disabled="toggling || !canEnable" @click="setEnabled(true)">
                                <span v-if="toggling" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                <i v-else class="bi bi-play-fill me-1"></i>{{ $t('admin.connectors.ldap.actions.enable') }}
                            </button>
                            <button v-else type="button" class="btn btn-outline-danger" :disabled="toggling"
                                @click="setEnabled(false)">
                                <span v-if="toggling" class="spinner-border spinner-border-sm me-1" role="status"></span>
                                <i v-else class="bi bi-stop-fill me-1"></i>{{ $t('admin.connectors.ldap.actions.disable') }}
                            </button>
                        </div>
                        <p v-if="!enabled && !canEnable" class="small text-secondary mb-0">
                            {{ dirty ? $t('admin.connectors.ldap.status.saveFirst') : $t('admin.connectors.ldap.status.configureFirst') }}
                        </p>
                    </div>
                </article>
            </div>
        </div>
    </div>
</template>
