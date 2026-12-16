<script setup>
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue';
import { Modal } from 'bootstrap';
import axios from 'axios';
import ApiTokenCreateModal from '@/components/ApiTokenCreateModal.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import { hueOf } from '@/components/admin/ui/identity.js';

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
    <!-- Carte complète : s'insère telle quelle dans « Mon compte » et dans l'administration. -->
    <AdminCard :title="isAdmin ? '' : $t('apitokens.header')" :hint="isAdmin ? '' : $t('apitokens.hint')" flush>
        <template v-if="!isAdmin" #tools>
            <RouterLink :to="{ name: 'apidocs' }" class="adm-btn is-plain">
                <i class="bi bi-braces"></i>{{ $t('apidocs.link') }}
            </RouterLink>
            <button type="button" class="adm-btn is-primary" @click="createModal?.open()">
                <i class="bi bi-plus-lg"></i>{{ $t('apitokens.create.button') }}
            </button>
        </template>

        <div v-if="loadError" class="adm-banner is-danger m-3" role="alert">
            <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
            <span>{{ loadError }}</span>
        </div>

        <div v-if="isLoading" class="adm-empty">
            <span class="spinner-border spinner-border-sm" role="status" aria-hidden="true"></span>
        </div>

        <div v-else-if="tokens.length === 0" class="adm-empty">
            <span class="adm-empty-icon"><i class="bi bi-key" aria-hidden="true"></i></span>
            <p class="adm-empty-text">{{ $t('apitokens.empty') }}</p>
        </div>

        <div v-else class="adm-table-wrap">
            <table class="adm-table">
                <thead>
                    <tr>
                        <th scope="col">{{ $t('apitokens.name') }}</th>
                        <th v-if="isAdmin" scope="col">{{ $t('apitokens.owner') }}</th>
                        <th scope="col">{{ $t('apitokens.scope') }}</th>
                        <th scope="col">{{ $t('apitokens.expiration') }}</th>
                        <th scope="col">{{ $t('apitokens.lastUsed') }}</th>
                        <th scope="col" class="is-end">{{ $t('admin.users.actions') }}</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="token in tokens" :key="token.id">
                        <td>
                            <div class="adm-identity">
                                <span class="adm-avatar is-square" :style="{ '--adm-h': hueOf(token.name) }"
                                    aria-hidden="true"><i class="bi bi-key-fill"></i></span>
                                <span>
                                    <span class="adm-identity-name">{{ token.name }}</span>
                                    <span class="adm-identity-meta adm-mono">{{ token.prefix }}…</span>
                                </span>
                            </div>
                        </td>
                        <td v-if="isAdmin">{{ token.user_name || `#${token.user}` }}</td>
                        <td>
                            <span class="adm-pill"
                                :style="{ '--adm-c': token.scope === 'write' ? TONES.warn : TONES.info }">
                                <i :class="token.scope === 'write' ? 'bi bi-pencil-fill' : 'bi bi-eye-fill'"
                                    aria-hidden="true"></i>{{ $t(`apitokens.scopes.${token.scope}`) }}
                            </span>
                        </td>
                        <td>
                            <span v-if="!token.expires_at" class="adm-none">{{ $t('apitokens.expirations.never') }}</span>
                            <span v-else-if="isExpired(token)" class="adm-pill" :style="{ '--adm-c': TONES.danger }">
                                <i class="bi bi-clock-history" aria-hidden="true"></i>{{ $t('apitokens.expired') }}
                            </span>
                            <span v-else>{{ formatDate(token.expires_at) }}</span>
                        </td>
                        <td>
                            <span v-if="token.last_used_at">{{ formatDate(token.last_used_at) }}</span>
                            <span v-else class="adm-none">{{ $t('apitokens.neverUsed') }}</span>
                        </td>
                        <td class="is-end">
                            <button type="button" class="adm-action is-danger" :title="$t('apitokens.revoke.button')"
                                :aria-label="$t('apitokens.revoke.button')" @click="askRevoke(token)">
                                <i class="bi bi-trash3"></i>
                            </button>
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>

        <ApiTokenCreateModal v-if="!isAdmin" ref="createModal" @created="fetchTokens" />

        <div ref="revokeElement" class="modal fade adm-modal is-danger" tabindex="-1"
            aria-labelledby="apiTokenRevokeTitle" aria-hidden="true">
            <div class="modal-dialog modal-dialog-centered">
                <div class="modal-content">
                    <div class="modal-header">
                        <span class="adm-modal-icon"><i class="bi bi-trash3-fill" aria-hidden="true"></i></span>
                        <div class="flex-grow-1">
                            <h2 id="apiTokenRevokeTitle" class="modal-title">{{ $t('apitokens.revoke.title') }}</h2>
                            <p v-if="revokeTarget" class="adm-modal-sub">
                                {{ revokeTarget.name }} · <span class="adm-mono">{{ revokeTarget.prefix }}…</span>
                                <span v-if="isAdmin && revokeTarget.user_name"> · {{ revokeTarget.user_name }}</span>
                            </p>
                        </div>
                        <button type="button" class="btn-close" data-bs-dismiss="modal"
                            :aria-label="$t('global.close')"></button>
                    </div>
                    <div class="modal-body">
                        <p class="mb-0">{{ $t('apitokens.revoke.text') }}</p>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                            {{ $t('global.cancel') }}
                        </button>
                        <button type="button" class="adm-btn is-danger" :disabled="isRevoking" @click="confirmRevoke">
                            <span v-if="isRevoking" class="spinner-border spinner-border-sm" role="status"
                                aria-hidden="true"></span>
                            <i v-else class="bi bi-trash3"></i>{{ $t('apitokens.revoke.button') }}
                        </button>
                    </div>
                </div>
            </div>
        </div>
    </AdminCard>
</template>
