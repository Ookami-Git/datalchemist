<script setup>
// Connecteur LDAP : authentification des comptes de type « ldap » auprès d'un
// annuaire. La configuration reste portée par les paramètres `ldap_*` de
// l'instance ; cet écran n'en est que le formulaire.
import { computed, inject, onMounted, ref } from 'vue';
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import AdminTip from './ui/AdminTip.vue';
import { CONNECTOR_COLORS, TONES } from './ui/tones.js';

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
    auto_create: 'ldap_auto_create',
};
const BOOLEANS = ['ssl', 'skip_verify', 'auto_create'];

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
    ? { key: 'enabled', color: TONES.ok, icon: 'bi bi-check-circle-fill' }
    : { key: 'disabled', color: TONES.off, icon: 'bi bi-pause-circle' }));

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
    <AdminPage :title="$t('admin.connectors.ldap.cardTitle')" :subtitle="$t('admin.connectors.ldap.cardDescription')"
        icon="bi bi-diagram-3-fill" :color="CONNECTOR_COLORS.ldap" :back="$t('admin.connectors.header')"
        @back="emit('back')">
        <template #side>
            <span class="adm-pill" :style="{ '--adm-c': stateChip.color }">
                <i :class="stateChip.icon" aria-hidden="true"></i>
                {{ $t(`admin.connectors.ldap.state.${stateChip.key}`) }}
            </span>
        </template>

        <div v-if="error" class="adm-banner is-danger" role="alert">
            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i>
            <span>{{ error }}</span>
            <button type="button" class="btn-close" :aria-label="$t('global.close')" @click="error = ''"></button>
        </div>

        <div class="adm-grid is-wide-left">
            <!-- Configuration -->
            <AdminCard :title="$t('admin.connectors.ldap.title')" :hint="$t('admin.connectors.ldap.description')">
                <div v-if="loading || !form" class="adm-skeleton" aria-hidden="true"></div>

                <form v-else class="adm-form" @submit.prevent>
                    <p class="adm-subtitle">{{ $t('admin.connectors.ldap.form.groups.server') }}</p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-host">{{ $t('admin.connectors.ldap.form.server') }}</label>
                            <input id="ldap-host" type="text" class="adm-input" v-model="form.host"
                                placeholder="ldap.example.com">
                        </div>
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-port">{{ $t('admin.connectors.ldap.form.port') }}</label>
                            <input id="ldap-port" type="number" class="adm-input" placeholder="389 / 636" min="0"
                                v-model="form.port">
                        </div>
                    </div>
                    <div class="adm-form-row">
                        <label class="adm-switch">
                            <input type="checkbox" role="switch" v-model="form.ssl">
                            <span class="adm-switch-track"></span>
                            <span class="adm-switch-label">{{ $t('admin.connectors.ldap.form.ssl') }}</span>
                        </label>
                        <label class="adm-switch">
                            <input type="checkbox" role="switch" v-model="form.skip_verify">
                            <span class="adm-switch-track"></span>
                            <span class="adm-switch-label">{{ $t('admin.connectors.ldap.form.skipverify') }}</span>
                        </label>
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.ldap.form.groups.search') }}</p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-base-dn">{{ $t('admin.connectors.ldap.form.basedn') }}</label>
                            <input id="ldap-base-dn" type="text" class="adm-input" v-model="form.base_dn"
                                placeholder="dc=example,dc=com">
                        </div>
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-filter">{{ $t('admin.connectors.ldap.form.login') }}</label>
                            <input id="ldap-filter" type="text" class="adm-input" v-model="form.filter"
                                placeholder="uid, samaccountname, mail, ...">
                        </div>
                    </div>

                    <p class="adm-subtitle">
                        {{ $t('admin.connectors.ldap.status.bind') }}
                        <AdminTip :text="$t('admin.connectors.ldap.form.bindHelp')" />
                    </p>
                    <div class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-user">{{ $t('admin.connectors.ldap.form.user') }}</label>
                            <input id="ldap-user" type="text" class="adm-input" v-model="form.user" autocomplete="off">
                        </div>
                        <div class="adm-field">
                            <label class="adm-label" for="ldap-password">{{ $t('admin.connectors.ldap.form.password') }}</label>
                            <input id="ldap-password" type="password" class="adm-input" v-model="form.password"
                                autocomplete="new-password">
                        </div>
                    </div>

                    <p class="adm-subtitle">{{ $t('admin.connectors.ldap.form.groups.groups') }}</p>
                    <!-- Le (?) reste hors du <label> : un clic dessus ne bascule pas l'interrupteur. -->
                    <div class="adm-with-tip">
                        <label class="adm-switch">
                            <input type="checkbox" role="switch" v-model="form.auto_create">
                            <span class="adm-switch-track"></span>
                            <span class="adm-switch-label">{{ $t('admin.connectors.ldap.form.autoCreate') }}</span>
                        </label>
                        <AdminTip :text="$t('admin.connectors.ldap.form.autoCreateHelp')" />
                    </div>

                    <p v-if="testResult" class="adm-note"
                        :style="{ '--adm-c': testResult.reachable ? (testResult.base_dn_found ? TONES.ok : TONES.warn) : TONES.danger }">
                        <template v-if="!testResult.reachable">
                            <i class="bi bi-x-octagon-fill" aria-hidden="true"></i><span>{{ testResult.error }}</span>
                        </template>
                        <template v-else-if="testResult.base_dn_found">
                            <i class="bi bi-check-circle-fill" aria-hidden="true"></i>
                            <span>
                                {{ $t('admin.connectors.ldap.test.ok') }} —
                                {{ testResult.anonymous ? $t('admin.connectors.ldap.test.anonymous') : $t('admin.connectors.ldap.test.bound') }}
                                ({{ testResult.address }})
                            </span>
                        </template>
                        <template v-else>
                            <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                            <span>{{ $t('admin.connectors.ldap.test.reachable') }} — {{ testResult.error }}</span>
                        </template>
                    </p>
                </form>

                <template v-if="!loading && form" #foot>
                    <span v-if="notice === 'saved'" class="adm-inline-status">
                        <i class="bi bi-check2"></i>{{ $t('admin.connectors.ldap.saved') }}
                    </span>
                    <button type="button" class="adm-btn is-plain" :disabled="testing || !form.host"
                        @click="testConnection">
                        <span v-if="testing" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-wifi"></i>{{ $t('admin.connectors.ldap.actions.test') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" :disabled="saving || !dirty" @click="saveSettings">
                        <span v-if="saving" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-check-lg"></i>{{ $t('admin.connectors.ldap.actions.save') }}
                    </button>
                </template>
            </AdminCard>

            <!-- État -->
            <AdminCard :title="$t('admin.connectors.ldap.status.title')">
                <div class="adm-form">
                    <dl class="adm-facts">
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.ldap.status.directory') }}</dt>
                            <dd>
                                <code v-if="address">{{ address }}</code>
                                <template v-else>{{ $t('admin.connectors.list.notConfigured') }}</template>
                            </dd>
                        </div>
                        <div class="adm-fact">
                            <dt>{{ $t('admin.connectors.ldap.status.bind') }}</dt>
                            <dd>{{ original?.user || $t('admin.connectors.ldap.status.anonymous') }}</dd>
                        </div>
                    </dl>

                    <p class="adm-note">
                        <i class="bi bi-people-fill" aria-hidden="true"></i>
                        <span>
                            <template v-if="original?.auto_create">
                                {{ $t('admin.connectors.ldap.status.autoCreateHint') }}
                                <RouterLink :to="{ name: 'admin', params: { page: 'groups' } }" class="adm-link">
                                    {{ $t('admin.groups.header') }}
                                </RouterLink>
                            </template>
                            <template v-else>
                                {{ $t('admin.connectors.ldap.status.usersHint') }}
                                <RouterLink :to="{ name: 'admin', params: { page: 'users' } }" class="adm-link">
                                    {{ $t('admin.users.header') }}
                                </RouterLink>
                            </template>
                        </span>
                    </p>

                    <p v-if="!enabled && !canEnable" class="adm-help">
                        {{ dirty ? $t('admin.connectors.ldap.status.saveFirst') : $t('admin.connectors.ldap.status.configureFirst') }}
                    </p>
                </div>

                <template #foot>
                    <button v-if="!enabled" type="button" class="adm-btn is-primary" :style="{ '--adm-c': TONES.ok }"
                        :disabled="toggling || !canEnable" @click="setEnabled(true)">
                        <span v-if="toggling" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-play-circle-fill"></i>{{ $t('admin.connectors.ldap.actions.enable') }}
                    </button>
                    <button v-else type="button" class="adm-btn is-plain" :disabled="toggling"
                        @click="setEnabled(false)">
                        <span v-if="toggling" class="spinner-border" role="status"></span>
                        <i v-else class="bi bi-stop-circle"></i>{{ $t('admin.connectors.ldap.actions.disable') }}
                    </button>
                </template>
            </AdminCard>
        </div>
    </AdminPage>
</template>
