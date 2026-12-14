<script setup>
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
import { Modal } from 'bootstrap';
import axios from 'axios';
import ApiTokenCreateModal from '@/components/ApiTokenCreateModal.vue';

const props = defineProps({
    // 'self' : les jetons de l'utilisateur connecté, avec création.
    // 'admin' : les jetons de tout le monde, révocation seule.
    mode: {
        type: String,
        default: 'self',
    },
});

const apiUrl = inject('apiUrl');
const i18n = inject('i18n');

const isAdmin = computed(() => props.mode === 'admin');
const endpoint = computed(() => (isAdmin.value ? `${apiUrl}/tokens` : `${apiUrl}/user/tokens`));

const tokens = ref([]);
const isLoading = ref(true);
const loadError = ref('');
const createModal = ref(null);
const revokeElement = ref(null);
const revokeTarget = ref(null);
const isRevoking = ref(false);
let revokeModal = null;

function formatDate(value) {
    if (!value) {
        return '';
    }
    return new Date(value).toLocaleString(i18n?.global?.locale?.value || undefined, {
        dateStyle: 'medium',
        timeStyle: 'short',
    });
}

function isExpired(token) {
    return !!token.expires_at && new Date(token.expires_at) <= new Date();
}

async function fetchTokens() {
    isLoading.value = true;
    loadError.value = '';
    try {
        const response = await axios.get(endpoint.value);
        tokens.value = response.data || [];
    } catch (error) {
        loadError.value = error?.response?.data?.error || error.message;
    } finally {
        isLoading.value = false;
    }
}

function askRevoke(token) {
    revokeTarget.value = token;
    revokeModal?.show();
}

async function confirmRevoke() {
    if (!revokeTarget.value) {
        return;
    }
    isRevoking.value = true;
    try {
        await axios.delete(`${endpoint.value}/${revokeTarget.value.id}`);
        revokeModal?.hide();
        await fetchTokens();
    } catch (error) {
        loadError.value = error?.response?.data?.error || error.message;
        revokeModal?.hide();
    } finally {
        isRevoking.value = false;
    }
}

onMounted(() => {
    revokeModal = new Modal(revokeElement.value);
    fetchTokens();
});

onBeforeUnmount(() => {
    revokeModal?.dispose();
    revokeModal = null;
});
</script>

<template>
    <div>
        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
            <p class="mb-0 small text-secondary">
                {{ isAdmin ? $t('apitokens.adminHint') : $t('apitokens.hint') }}
            </p>
            <div v-if="!isAdmin" class="d-flex flex-wrap gap-2">
                <RouterLink :to="{ name: 'apidocs' }" class="btn btn-outline-secondary">
                    <i class="bi bi-braces me-1"></i>{{ $t('apidocs.link') }}
                </RouterLink>
                <button type="button" class="btn btn-outline-primary" @click="createModal?.open()">
                    <i class="bi bi-plus-lg me-1"></i>{{ $t('apitokens.create.button') }}
                </button>
            </div>
        </div>

        <div v-if="loadError" class="alert alert-danger py-2" role="alert">{{ loadError }}</div>

        <div class="table-responsive">
            <table class="table align-middle mb-0">
                <thead>
                    <tr>
                        <th scope="col">{{ $t('apitokens.name') }}</th>
                        <th v-if="isAdmin" scope="col">{{ $t('apitokens.owner') }}</th>
                        <th scope="col">{{ $t('apitokens.scope') }}</th>
                        <th scope="col">{{ $t('apitokens.expiration') }}</th>
                        <th scope="col">{{ $t('apitokens.lastUsed') }}</th>
                        <th scope="col" class="text-end">{{ $t('admin.users.actions') }}</th>
                    </tr>
                </thead>
                <tbody class="table-group-divider">
                    <tr v-if="isLoading">
                        <td :colspan="isAdmin ? 6 : 5" class="text-center py-4">
                            <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
                        </td>
                    </tr>
                    <tr v-else-if="tokens.length === 0">
                        <td :colspan="isAdmin ? 6 : 5" class="text-center text-secondary py-4">
                            {{ $t('apitokens.empty') }}
                        </td>
                    </tr>
                    <tr v-for="token in tokens" v-else :key="token.id" :class="{ 'text-secondary': isExpired(token) }">
                        <td>
                            <div class="fw-semibold">{{ token.name }}</div>
                            <code class="small">{{ token.prefix }}…</code>
                        </td>
                        <td v-if="isAdmin">{{ token.user_name || `#${token.user}` }}</td>
                        <td>
                            <span class="badge rounded-pill"
                                :class="token.scope === 'write' ? 'text-bg-warning' : 'text-bg-info'">
                                {{ $t(`apitokens.scopes.${token.scope}`) }}
                            </span>
                        </td>
                        <td>
                            <span v-if="!token.expires_at">{{ $t('apitokens.expirations.never') }}</span>
                            <span v-else-if="isExpired(token)" class="badge text-bg-secondary">
                                {{ $t('apitokens.expired') }}
                            </span>
                            <span v-else>{{ formatDate(token.expires_at) }}</span>
                        </td>
                        <td>{{ token.last_used_at ? formatDate(token.last_used_at) : $t('apitokens.neverUsed') }}</td>
                        <td class="text-end">
                            <button type="button" class="btn btn-sm btn-outline-danger" @click="askRevoke(token)"
                                :title="$t('apitokens.revoke.button')">
                                <i class="bi bi-trash"></i>
                            </button>
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>

        <ApiTokenCreateModal v-if="!isAdmin" ref="createModal" @created="fetchTokens" />

        <div ref="revokeElement" class="modal fade" tabindex="-1" aria-labelledby="apiTokenRevokeTitle"
            aria-hidden="true">
            <div class="modal-dialog modal-dialog-centered">
                <div class="modal-content">
                    <div class="modal-header">
                        <h1 id="apiTokenRevokeTitle" class="modal-title fs-5">{{ $t('apitokens.revoke.title') }}</h1>
                        <button type="button" class="btn-close" data-bs-dismiss="modal"
                            :aria-label="$t('global.close')"></button>
                    </div>
                    <div class="modal-body">
                        <p class="mb-1">{{ $t('apitokens.revoke.text') }}</p>
                        <p v-if="revokeTarget" class="mb-0 fw-semibold">
                            {{ revokeTarget.name }} <code>{{ revokeTarget.prefix }}…</code>
                            <span v-if="isAdmin && revokeTarget.user_name"> ({{ revokeTarget.user_name }})</span>
                        </p>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
                            {{ $t('global.cancel') }}
                        </button>
                        <button type="button" class="btn btn-danger" :disabled="isRevoking" @click="confirmRevoke">
                            <span v-if="isRevoking" class="spinner-border spinner-border-sm me-2" role="status"
                                aria-hidden="true"></span>
                            {{ $t('apitokens.revoke.button') }}
                        </button>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
