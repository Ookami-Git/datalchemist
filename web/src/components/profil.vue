<script setup>
import { computed, ref, onMounted, onBeforeUnmount, inject, watch } from "vue";
import axios from 'axios';
import PasswordChangeModal from '@/components/PasswordChangeModal.vue';
import ApiTokens from '@/components/ApiTokens.vue';

const apiUrl = inject('apiUrl');
const parameter = inject('parameters');

const user = ref(null)
const savingField = ref('')
const passwordModal = ref(null)
const toast = ref(null)
let toastTimer = null

const languageOptions = [
    { id: 'default', labelKey: 'profil.defaultLanguage', icon: 'bi bi-globe2' },
    { id: 'en', label: 'English', flagCode: 'gb' },
    { id: 'fr', label: 'Français', flagCode: 'fr' },
]

const themeOptions = [
    { id: 'light', labelKey: 'admin.global.light', icon: 'bi bi-brightness-high-fill' },
    { id: 'dark', labelKey: 'admin.global.dark', icon: 'bi bi-moon-stars-fill' },
    { id: 'default', labelKey: 'profil.defaultPreview', icon: 'bi bi-display' },
]

const ACCOUNT_TYPES = {
    local: { labelKey: 'admin.users.local', icon: 'bi bi-person-lock' },
    ldap: { labelKey: 'admin.users.ldap', icon: 'bi bi-diagram-3' },
    gitlab: { labelKey: 'admin.users.gitlab', icon: 'bi bi-gitlab' },
}

const userInitial = computed(() => user.value?.name?.trim()?.charAt(0)?.toUpperCase() || '?')
const accountType = computed(() => ACCOUNT_TYPES[user.value?.type] || { labelKey: '', icon: 'bi bi-person' })
const isAdmin = computed(() => parameter?.value?.isAdmin === true)

// Seuls les comptes locaux ont un mot de passe ici : l'annuaire LDAP ou GitLab
// gère celui des autres, l'API refuserait le changement.
const isLocalUser = computed(() => user.value?.type === 'local')
const managedPasswordKey = computed(() => (user.value?.type === 'gitlab' ? 'password.gitlab' : 'password.managed'))

function showToast(messageKey, variant = 'success') {
    clearTimeout(toastTimer)
    toast.value = { messageKey, variant }
    toastTimer = setTimeout(() => {
        toast.value = null
    }, 2600)
}

const fetchUser = async () => {
    try {
        const response = await axios.get(`${apiUrl}/user`)
        user.value = response.data
    } catch (error) {
        console.error(`Erreur lors de la récupération de l'utilisateur`, error)
    }
};

// Chaque choix est enregistré aussitôt : il n'y a que deux réglages, un bouton
// de validation ne ferait qu'ajouter un clic. En cas d'échec, on revient à la
// valeur précédente pour que l'écran ne mente pas.
async function savePreference(field, value) {
    if (!user.value || user.value[field] === value || savingField.value) {
        return
    }
    const previous = user.value[field]
    user.value[field] = value
    savingField.value = field
    try {
        await axios.put(`${apiUrl}/user`, { lang: user.value.lang || 'default', theme: user.value.theme || 'default' })
        showToast('profil.savesuccess')
    } catch (error) {
        user.value[field] = previous
        showToast('profil.saveerror', 'danger')
        console.error('Erreur lors de la mise a jour du profil', error?.response?.data || error)
    } finally {
        savingField.value = ''
    }
}

watch(user, () => {
    if (!user.value) {
        return
    }
    if (user.value.theme !== "default") {
        parameter.value.theme = user.value.theme
    }
    if (user.value.lang !== "default") {
        parameter.value.lang = user.value.lang
    }
}, { deep: true });

watch(parameter, () => {
    localStorage.setItem('reloadparameters', true);
}, { deep: true });

onMounted(fetchUser);

onBeforeUnmount(() => clearTimeout(toastTimer));
</script>

<template>
    <section class="profile-page container-fluid py-2 py-lg-3">
        <template v-if="user">
            <header class="card profile-hero border-0 shadow-sm mb-3">
                <div class="card-body d-flex flex-wrap align-items-center gap-3">
                    <div class="profile-avatar" aria-hidden="true">{{ userInitial }}</div>
                    <div class="flex-grow-1 min-w-0">
                        <p class="profile-kicker mb-1">{{ $t('profil.header') }}</p>
                        <h4 class="mb-0 text-truncate">{{ user.name }}</h4>
                    </div>
                    <div class="d-flex flex-wrap gap-2 profile-badges">
                        <span v-if="accountType.labelKey" class="badge rounded-pill profile-pill">
                            <i :class="[accountType.icon, 'me-1']"></i>{{ $t(accountType.labelKey) }}
                        </span>
                        <span v-if="isAdmin" class="badge rounded-pill profile-pill is-admin">
                            <i class="bi bi-shield-check me-1"></i>{{ $t('profil.admin') }}
                        </span>
                    </div>
                </div>
            </header>

            <div class="row g-3">
                <div class="col-12 col-lg-5 col-xxl-4 d-flex flex-column gap-3">
                    <article class="card profile-card border-0 shadow-sm">
                        <div class="card-body">
                            <h5 class="profile-card-title">
                                <i class="bi bi-sliders"></i>{{ $t('profil.parameters') }}
                            </h5>

                            <div class="mb-3">
                                <span class="form-label d-block">{{ $t('profil.language') }}</span>
                                <div class="segmented" role="radiogroup" :aria-label="$t('profil.language')">
                                    <button v-for="l in languageOptions" :key="l.id" type="button" role="radio"
                                        class="segmented-btn" :class="{ 'is-active': user.lang === l.id }"
                                        :aria-checked="user.lang === l.id" :disabled="!!savingField"
                                        @click="savePreference('lang', l.id)">
                                        <span v-if="l.flagCode" class="lang-flag fi" :class="`fi-${l.flagCode}`"
                                            aria-hidden="true"></span>
                                        <i v-else :class="l.icon" aria-hidden="true"></i>
                                        <span>{{ l.labelKey ? $t(l.labelKey) : l.label }}</span>
                                    </button>
                                </div>
                            </div>

                            <div>
                                <span class="form-label d-block">{{ $t('profil.theme') }}</span>
                                <div class="segmented" role="radiogroup" :aria-label="$t('profil.theme')">
                                    <button v-for="t in themeOptions" :key="t.id" type="button" role="radio"
                                        class="segmented-btn" :class="{ 'is-active': user.theme === t.id }"
                                        :aria-checked="user.theme === t.id" :disabled="!!savingField"
                                        @click="savePreference('theme', t.id)">
                                        <i :class="t.icon" aria-hidden="true"></i>
                                        <span>{{ $t(t.labelKey) }}</span>
                                    </button>
                                </div>
                            </div>
                        </div>
                    </article>

                    <article class="card profile-card border-0 shadow-sm">
                        <div class="card-body">
                            <h5 class="profile-card-title">
                                <i class="bi bi-shield-lock"></i>{{ $t('profil.security') }}
                            </h5>

                            <div class="security-row" :class="{ 'is-managed': !isLocalUser }">
                                <span class="security-icon" aria-hidden="true">
                                    <i :class="isLocalUser ? 'bi bi-key' : accountType.icon"></i>
                                </span>
                                <div class="flex-grow-1 min-w-0">
                                    <p class="security-title mb-1">
                                        {{ isLocalUser ? $t('password.local.title') : $t(`${managedPasswordKey}.title`) }}
                                    </p>
                                    <p class="mb-0 small text-secondary">
                                        {{ isLocalUser ? $t('password.local.text') : $t(`${managedPasswordKey}.text`) }}
                                    </p>
                                </div>
                            </div>

                            <button v-if="isLocalUser" type="button" class="btn btn-outline-primary w-100 mt-3 profile-btn"
                                @click="passwordModal?.open()">
                                <i class="bi bi-key me-2"></i>{{ $t('password.change') }}
                            </button>
                        </div>
                    </article>
                </div>

                <div class="col-12 col-lg-7 col-xxl-8">
                    <article class="card profile-card border-0 shadow-sm h-100">
                        <div class="card-body">
                            <h5 class="profile-card-title">
                                <i class="bi bi-key-fill"></i>{{ $t('apitokens.header') }}
                            </h5>
                            <ApiTokens mode="self" />
                        </div>
                    </article>
                </div>
            </div>

            <PasswordChangeModal v-if="isLocalUser" ref="passwordModal" :username="user.name"
                @changed="showToast('password.success')" />
        </template>

        <div v-else class="row g-3">
            <div class="col-12">
                <div class="card profile-card border-0 shadow-sm placeholder-glow">
                    <div class="card-body d-flex align-items-center gap-3">
                        <span class="placeholder profile-avatar"></span>
                        <span class="placeholder col-3"></span>
                    </div>
                </div>
            </div>
            <div class="col-12 col-lg-5 col-xxl-4">
                <div class="card profile-card border-0 shadow-sm placeholder-glow">
                    <div class="card-body">
                        <span class="placeholder col-6 mb-3"></span>
                        <span class="placeholder col-12 mb-2"></span>
                        <span class="placeholder col-12"></span>
                    </div>
                </div>
            </div>
            <div class="col-12 col-lg-7 col-xxl-8">
                <div class="card profile-card border-0 shadow-sm placeholder-glow">
                    <div class="card-body">
                        <span class="placeholder col-4 mb-3"></span>
                        <span class="placeholder col-12 mb-2"></span>
                        <span class="placeholder col-10"></span>
                    </div>
                </div>
            </div>
        </div>

        <div class="profile-toast-wrapper" aria-live="polite" aria-atomic="true">
            <transition name="profile-toast">
                <div v-if="toast" class="alert profile-toast d-inline-flex align-items-center gap-2"
                    :class="`is-${toast.variant}`" role="status">
                    <i :class="toast.variant === 'success' ? 'bi bi-check-circle-fill' : 'bi bi-exclamation-triangle-fill'"></i>
                    <span>{{ $t(toast.messageKey) }}</span>
                </div>
            </transition>
        </div>
    </section>
</template>

<style scoped>
.profile-page {
    max-width: 1400px;
}

.min-w-0 {
    min-width: 0;
}

.profile-hero,
.profile-card {
    border: 1px solid var(--bs-border-color-translucent) !important;
    border-radius: 1rem;
}

.profile-hero {
    position: relative;
    overflow: hidden;
    background: linear-gradient(120deg, var(--bs-primary-bg-subtle) 0%, var(--bs-body-bg) 55%);
}

.profile-hero::after {
    content: '';
    position: absolute;
    right: -3.25rem;
    top: -3.5rem;
    width: 12.5rem;
    height: 12.5rem;
    border-radius: 50%;
    background: radial-gradient(circle, rgba(var(--bs-primary-rgb), 0.2) 0%, rgba(var(--bs-primary-rgb), 0) 72%);
    pointer-events: none;
}

.profile-badges {
    position: relative;
    z-index: 1;
}

.profile-avatar {
    width: 3.2rem;
    height: 3.2rem;
    border-radius: 0.85rem;
    display: grid;
    place-items: center;
    flex-shrink: 0;
    color: #fff;
    font-weight: 700;
    font-size: 1.2rem;
    background: linear-gradient(145deg, rgba(var(--bs-primary-rgb), 0.95), rgba(var(--bs-primary-rgb), 0.7));
    box-shadow: 0 0.55rem 1.4rem rgba(var(--bs-primary-rgb), 0.28);
}

.profile-kicker {
    font-size: 0.72rem;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--bs-secondary-color);
}

.profile-pill {
    display: inline-flex;
    align-items: center;
    padding: 0.45em 0.8em;
    border: 1px solid var(--bs-border-color-translucent);
    background: var(--bs-body-bg);
    color: var(--bs-emphasis-color);
    font-weight: 500;
}

.profile-pill.is-admin {
    border-color: rgba(var(--bs-success-rgb), 0.45);
    background: rgba(var(--bs-success-rgb), 0.12);
}

.profile-card .card-body {
    padding: 1.25rem 1.4rem;
}

.profile-card-title {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    font-size: 1.05rem;
    font-weight: 600;
    margin-bottom: 1rem;
}

.profile-card-title i {
    color: rgb(var(--bs-primary-rgb));
}

.profile-card .form-label {
    font-weight: 600;
    font-size: 0.9rem;
    margin-bottom: 0.4rem;
}

.lang-flag {
    width: 1.05rem;
    height: 0.78rem;
    border-radius: 0.2rem;
    border: 1px solid rgba(0, 0, 0, 0.18);
    flex-shrink: 0;
}

/* Sélecteur segmenté : un seul choix parmi trois, enregistré au clic. */
.segmented {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.25rem;
    padding: 0.25rem;
    border: 1px solid var(--bs-border-color);
    border-radius: 0.85rem;
    background: var(--bs-tertiary-bg);
}

.segmented-btn {
    border: 1px solid transparent;
    background: transparent;
    color: var(--bs-secondary-color);
    border-radius: 0.65rem;
    min-height: 2.35rem;
    padding: 0.3rem 0.4rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    font-size: 0.88rem;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    transition: background-color 0.18s ease, color 0.18s ease, box-shadow 0.18s ease;
}

.segmented-btn:hover:not(:disabled) {
    color: var(--bs-emphasis-color);
}

.segmented-btn.is-active {
    background: var(--bs-body-bg);
    border-color: rgba(var(--bs-primary-rgb), 0.45);
    color: var(--bs-emphasis-color);
    box-shadow: 0 0.2rem 0.6rem rgba(0, 0, 0, 0.08);
}

.segmented-btn:disabled {
    cursor: progress;
}

.security-row {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    padding: 0.9rem 1rem;
    border: 1px solid var(--bs-border-color-translucent);
    border-radius: 0.85rem;
    background: var(--bs-tertiary-bg);
}

.security-icon {
    display: grid;
    place-items: center;
    width: 2.4rem;
    height: 2.4rem;
    border-radius: 0.7rem;
    font-size: 1.1rem;
    color: rgb(var(--bs-primary-rgb));
    background: rgba(var(--bs-primary-rgb), 0.12);
    flex-shrink: 0;
}

.security-row.is-managed .security-icon {
    color: var(--bs-secondary-color);
    background: var(--bs-secondary-bg);
}

.security-title {
    font-weight: 600;
    color: var(--bs-emphasis-color);
}

.profile-btn {
    border-radius: 0.75rem;
}

.profile-toast-wrapper {
    position: fixed;
    right: 1rem;
    bottom: 1rem;
    z-index: 1090;
    pointer-events: none;
}

.profile-toast {
    margin: 0;
    border-radius: 0.85rem;
    color: var(--bs-emphasis-color);
    box-shadow: 0 0.7rem 1.6rem rgba(0, 0, 0, 0.2);
}

.profile-toast.is-success {
    border: 1px solid rgba(var(--bs-success-rgb), 0.35);
    background: rgba(var(--bs-success-rgb), 0.13);
}

.profile-toast.is-success i {
    color: rgb(var(--bs-success-rgb));
}

.profile-toast.is-danger {
    border: 1px solid rgba(var(--bs-danger-rgb), 0.35);
    background: rgba(var(--bs-danger-rgb), 0.13);
}

.profile-toast.is-danger i {
    color: rgb(var(--bs-danger-rgb));
}

.profile-toast-enter-active,
.profile-toast-leave-active {
    transition: opacity 0.22s ease, transform 0.22s ease;
}

.profile-toast-enter-from,
.profile-toast-leave-to {
    opacity: 0;
    transform: translateY(0.55rem);
}

.placeholder.profile-avatar {
    box-shadow: none;
}

@media (max-width: 575.98px) {
    .segmented-btn span:not(.lang-flag) {
        font-size: 0.8rem;
    }

    .profile-toast-wrapper {
        left: 0.75rem;
        right: 0.75rem;
        bottom: 0.75rem;
    }

    .profile-toast {
        display: flex !important;
        justify-content: center;
        width: 100%;
    }
}
</style>
