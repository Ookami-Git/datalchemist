<script setup>
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { Modal } from 'bootstrap';
import axios from 'axios';

const apiUrl = inject('apiUrl');

const emit = defineEmits(['created']);

// Durées proposées, en jours ; 'custom' ouvre un champ date, 'never' n'expire pas.
const EXPIRATION_OPTIONS = ['7', '30', '90', '365', 'custom', 'never'];
const KNOWN_ERROR_CODES = ['invalid_name', 'invalid_scope', 'invalid_expiration'];

const modalElement = ref(null);
const nameInput = ref(null);
const tokenInput = ref(null);
let modalInstance = null;

const name = ref('');
const scope = ref('read');
const expiration = ref('30');
const customDate = ref('');
const isSubmitting = ref(false);
const errorCode = ref('');
const errorMessage = ref('');
const createdToken = ref('');
const copied = ref(false);

const minCustomDate = computed(() => {
    const tomorrow = new Date();
    tomorrow.setDate(tomorrow.getDate() + 1);
    return tomorrow.toISOString().slice(0, 10);
});

const expiresAt = computed(() => {
    if (expiration.value === 'never') {
        return null;
    }
    if (expiration.value === 'custom') {
        // Fin de journée locale : le jeton reste valable tout le jour choisi.
        return customDate.value ? new Date(`${customDate.value}T23:59:59`) : undefined;
    }
    const date = new Date();
    date.setDate(date.getDate() + Number(expiration.value));
    return date;
});

const canSubmit = computed(() =>
    !isSubmitting.value
    && !!name.value.trim()
    && name.value.trim().length <= 100
    && expiresAt.value !== undefined
);

const feedback = computed(() => {
    if (!errorCode.value && !errorMessage.value) {
        return null;
    }
    if (KNOWN_ERROR_CODES.includes(errorCode.value)) {
        return { key: `apitokens.error.${errorCode.value}`, text: '' };
    }
    return { key: 'apitokens.error.unknown', text: errorMessage.value };
});

function resetForm() {
    name.value = '';
    scope.value = 'read';
    expiration.value = '30';
    customDate.value = '';
    isSubmitting.value = false;
    errorCode.value = '';
    errorMessage.value = '';
    createdToken.value = '';
    copied.value = false;
}

function open() {
    resetForm();
    modalInstance?.show();
}

async function submit() {
    if (!canSubmit.value) {
        return;
    }
    isSubmitting.value = true;
    errorCode.value = '';
    errorMessage.value = '';

    try {
        const response = await axios.post(`${apiUrl}/user/tokens`, {
            name: name.value.trim(),
            scope: scope.value,
            expires_at: expiresAt.value ? expiresAt.value.toISOString() : null,
        });
        createdToken.value = response.data.token;
        emit('created');
        await nextTick();
        tokenInput.value?.select();
    } catch (error) {
        errorCode.value = error?.response?.data?.code || '';
        errorMessage.value = error?.response?.data?.error || '';
    } finally {
        isSubmitting.value = false;
    }
}

async function copyToken() {
    try {
        await navigator.clipboard.writeText(createdToken.value);
        copied.value = true;
    } catch {
        // Hors contexte sécurisé (HTTP), le presse-papiers est refusé : le
        // jeton reste sélectionné pour un copier manuel.
        tokenInput.value?.select();
    }
}

function handleShown() {
    nameInput.value?.focus();
}

function handleHidden() {
    // Le jeton en clair ne doit pas survivre à la fermeture de la fenêtre.
    resetForm();
}

onMounted(() => {
    modalInstance = new Modal(modalElement.value);
    modalElement.value.addEventListener('shown.bs.modal', handleShown);
    modalElement.value.addEventListener('hidden.bs.modal', handleHidden);
});

onBeforeUnmount(() => {
    modalElement.value?.removeEventListener('shown.bs.modal', handleShown);
    modalElement.value?.removeEventListener('hidden.bs.modal', handleHidden);
    modalInstance?.dispose();
    modalInstance = null;
});

defineExpose({ open });
</script>

<template>
    <div ref="modalElement" class="modal fade" tabindex="-1" aria-labelledby="apiTokenCreateTitle" aria-hidden="true"
        data-bs-backdrop="static">
        <div class="modal-dialog modal-dialog-centered">
            <div class="modal-content">
                <div class="modal-header">
                    <h1 id="apiTokenCreateTitle" class="modal-title fs-5">
                        <i class="bi bi-key me-2"></i>{{ $t('apitokens.create.title') }}
                    </h1>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>

                <form v-if="!createdToken" @submit.prevent="submit">
                    <div class="modal-body">
                        <div class="mb-3">
                            <label for="apiTokenName" class="form-label fw-semibold">{{ $t('apitokens.name') }}</label>
                            <input id="apiTokenName" ref="nameInput" v-model="name" type="text" class="form-control"
                                maxlength="100" :placeholder="$t('apitokens.create.namePlaceholder')" required>
                        </div>

                        <div class="mb-3">
                            <span class="form-label fw-semibold d-block">{{ $t('apitokens.scope') }}</span>
                            <div class="form-check">
                                <input id="apiTokenScopeRead" v-model="scope" class="form-check-input" type="radio"
                                    value="read">
                                <label class="form-check-label" for="apiTokenScopeRead">
                                    {{ $t('apitokens.scopes.read') }}
                                    <small class="d-block text-secondary">{{ $t('apitokens.scopes.readHint') }}</small>
                                </label>
                            </div>
                            <div class="form-check mt-1">
                                <input id="apiTokenScopeWrite" v-model="scope" class="form-check-input" type="radio"
                                    value="write">
                                <label class="form-check-label" for="apiTokenScopeWrite">
                                    {{ $t('apitokens.scopes.write') }}
                                    <small class="d-block text-secondary">{{ $t('apitokens.scopes.writeHint') }}</small>
                                </label>
                            </div>
                        </div>

                        <div class="mb-2">
                            <label for="apiTokenExpiration" class="form-label fw-semibold">
                                {{ $t('apitokens.expiration') }}
                            </label>
                            <select id="apiTokenExpiration" v-model="expiration" class="form-select">
                                <option v-for="option in EXPIRATION_OPTIONS" :key="option" :value="option">
                                    {{ $t(`apitokens.expirations.${option}`) }}
                                </option>
                            </select>
                            <input v-if="expiration === 'custom'" v-model="customDate" type="date"
                                class="form-control mt-2" :min="minCustomDate" required
                                :aria-label="$t('apitokens.expirations.custom')">
                            <small v-if="expiration === 'never'" class="d-block text-warning-emphasis mt-1">
                                <i class="bi bi-exclamation-triangle me-1"></i>{{ $t('apitokens.create.neverHint') }}
                            </small>
                        </div>

                        <div v-if="feedback" class="alert alert-danger py-2 mb-0 mt-3" role="alert">
                            {{ $t(feedback.key) }}<span v-if="feedback.text"> : {{ feedback.text }}</span>
                        </div>
                    </div>

                    <div class="modal-footer">
                        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
                            {{ $t('global.cancel') }}
                        </button>
                        <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
                            <span v-if="isSubmitting" class="spinner-border spinner-border-sm me-2" role="status"
                                aria-hidden="true"></span>
                            {{ $t('apitokens.create.submit') }}
                        </button>
                    </div>
                </form>

                <template v-else>
                    <div class="modal-body">
                        <div class="alert alert-warning d-flex gap-2 py-2" role="alert">
                            <i class="bi bi-exclamation-triangle-fill"></i>
                            <span>{{ $t('apitokens.create.copyNow') }}</span>
                        </div>
                        <div class="input-group">
                            <input ref="tokenInput" :value="createdToken" type="text"
                                class="form-control font-monospace" readonly @focus="$event.target.select()"
                                :aria-label="$t('apitokens.create.title')">
                            <button type="button" class="btn btn-outline-primary" @click="copyToken">
                                <i :class="copied ? 'bi bi-clipboard-check' : 'bi bi-clipboard'"></i>
                                <span class="ms-1">{{ copied ? $t('apitokens.create.copied') : $t('apitokens.create.copy') }}</span>
                            </button>
                        </div>
                        <p class="small text-secondary mt-3 mb-0">
                            {{ $t('apitokens.create.usage') }}
                            <code class="d-block mt-1">Authorization: Bearer {{ createdToken.slice(0, 12) }}…</code>
                        </p>
                    </div>
                    <div class="modal-footer">
                        <button type="button" class="btn btn-primary" data-bs-dismiss="modal">
                            {{ $t('apitokens.create.done') }}
                        </button>
                    </div>
                </template>
            </div>
        </div>
    </div>
</template>
