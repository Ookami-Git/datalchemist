<script setup>
import { computed, ref, onMounted, onBeforeUnmount, inject, watch } from "vue";
import axios from 'axios';
import PasswordChangeModal from '@/components/PasswordChangeModal.vue';
import ApiTokens from '@/components/ApiTokens.vue';
import AdminPage from '@/components/admin/ui/AdminPage.vue';
import AdminCard from '@/components/admin/ui/AdminCard.vue';
import { TONES } from '@/components/admin/ui/tones.js';
import { initialsOf } from '@/components/admin/ui/identity.js';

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
    local: { labelKey: 'admin.users.local', icon: 'bi bi-person-lock', color: TONES.info },
    ldap: { labelKey: 'admin.users.ldap', icon: 'bi bi-diagram-3', color: '139, 92, 246' },
    gitlab: { labelKey: 'admin.users.gitlab', icon: 'bi bi-gitlab', color: '245, 130, 32' },
}

const accountType = computed(() => ACCOUNT_TYPES[user.value?.type] || { labelKey: '', icon: 'bi bi-person', color: TONES.off })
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
    <!-- Même socle que l'administration, sans le panneau de navigation. -->
    <section class="adm is-single">
        <AdminPage v-if="user" :title="user.name" :subtitle="$t('profil.header')">
            <template #icon>{{ initialsOf(user.name) }}</template>
            <template #side>
                <span v-if="accountType.labelKey" class="adm-pill" :style="{ '--adm-c': accountType.color }">
                    <i :class="accountType.icon" aria-hidden="true"></i>{{ $t(accountType.labelKey) }}
                </span>
                <span v-if="isAdmin" class="adm-pill" :style="{ '--adm-c': TONES.ok }">
                    <i class="bi bi-shield-check" aria-hidden="true"></i>{{ $t('profil.admin') }}
                </span>
            </template>

            <div class="adm-grid is-profile">
                <div class="adm-stack">
                    <AdminCard :title="$t('profil.parameters')">
                        <div class="adm-form">
                            <div class="adm-field">
                                <span class="adm-label">{{ $t('profil.language') }}</span>
                                <div class="adm-filters is-even" role="radiogroup" :aria-label="$t('profil.language')">
                                    <button v-for="l in languageOptions" :key="l.id" type="button" role="radio"
                                        :class="{ 'is-active': user.lang === l.id }" :aria-checked="user.lang === l.id"
                                        :disabled="!!savingField" @click="savePreference('lang', l.id)">
                                        <span v-if="l.flagCode" class="profile-flag fi" :class="`fi-${l.flagCode}`"
                                            aria-hidden="true"></span>
                                        <i v-else :class="l.icon" aria-hidden="true"></i>
                                        {{ l.labelKey ? $t(l.labelKey) : l.label }}
                                    </button>
                                </div>
                            </div>

                            <div class="adm-field">
                                <span class="adm-label">{{ $t('profil.theme') }}</span>
                                <div class="adm-filters is-even" role="radiogroup" :aria-label="$t('profil.theme')">
                                    <button v-for="t in themeOptions" :key="t.id" type="button" role="radio"
                                        :class="{ 'is-active': user.theme === t.id }"
                                        :aria-checked="user.theme === t.id" :disabled="!!savingField"
                                        @click="savePreference('theme', t.id)">
                                        <i :class="t.icon" aria-hidden="true"></i>{{ $t(t.labelKey) }}
                                    </button>
                                </div>
                            </div>
                        </div>
                    </AdminCard>

                    <AdminCard v-if="user.groups?.length" :title="$t('profil.groups')">
                        <div class="adm-chips">
                            <span v-for="group in user.groups" :key="group.id" class="adm-pill"
                                :title="group.description || null">
                                <i class="bi bi-collection" aria-hidden="true"></i>{{ group.name }}
                            </span>
                        </div>
                    </AdminCard>

                    <AdminCard :title="$t('profil.security')">
                        <div class="profile-security">
                            <span class="adm-tree-icon" :style="isLocalUser ? null : { '--adm-c': TONES.off }"
                                aria-hidden="true">
                                <i :class="isLocalUser ? 'bi bi-key' : accountType.icon"></i>
                            </span>
                            <div>
                                <p class="profile-security-title">
                                    {{ isLocalUser ? $t('password.local.title') : $t(`${managedPasswordKey}.title`) }}
                                </p>
                                <p class="adm-help">
                                    {{ isLocalUser ? $t('password.local.text') : $t(`${managedPasswordKey}.text`) }}
                                </p>
                            </div>
                        </div>
                        <template v-if="isLocalUser" #foot>
                            <button type="button" class="adm-btn is-soft" @click="passwordModal?.open()">
                                <i class="bi bi-key"></i>{{ $t('password.change') }}
                            </button>
                        </template>
                    </AdminCard>
                </div>

                <ApiTokens mode="self" />
            </div>

            <PasswordChangeModal v-if="isLocalUser" ref="passwordModal" :username="user.name"
                @changed="showToast('password.success')" />
        </AdminPage>

        <div v-else class="adm-skeleton" aria-hidden="true"></div>

        <div class="profile-toast-wrapper" aria-live="polite" aria-atomic="true">
            <transition name="profile-toast">
                <div v-if="toast" class="profile-toast" :class="`is-${toast.variant}`" role="status">
                    <i :class="toast.variant === 'success' ? 'bi bi-check-circle-fill' : 'bi bi-exclamation-triangle-fill'"></i>
                    <span>{{ $t(toast.messageKey) }}</span>
                </div>
            </transition>
        </div>
    </section>
</template>

<style scoped>
.profile-flag {
    flex-shrink: 0;
    width: 1.05rem;
    height: 0.78rem;
    border: 1px solid rgba(0, 0, 0, 0.18);
    border-radius: 0.2rem;
}

.profile-security {
    display: flex;
    align-items: flex-start;
    gap: 0.85rem;
}

.profile-security-title {
    margin: 0 0 0.2rem;
    color: var(--adm-ink);
    font-weight: 600;
}

/* Confirmation d'enregistrement, en bas à droite. */
.profile-toast-wrapper {
    position: fixed;
    right: 1rem;
    bottom: 1rem;
    z-index: 1090;
    pointer-events: none;
}

.profile-toast {
    --toast-rgb: var(--bs-success-rgb);
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.7rem 1rem;
    border: 1px solid rgba(var(--toast-rgb), 0.4);
    border-radius: 0.85rem;
    background: var(--bs-body-bg);
    box-shadow: 0 0.7rem 1.6rem rgba(0, 0, 0, 0.2);
    color: var(--adm-ink);
    font-weight: 600;
}

.profile-toast.is-danger {
    --toast-rgb: var(--bs-danger-rgb);
}

.profile-toast i {
    color: rgb(var(--toast-rgb));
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

@media (max-width: 575.98px) {
    .profile-toast-wrapper {
        left: 0.75rem;
        right: 0.75rem;
        bottom: 0.75rem;
    }

    .profile-toast {
        display: flex;
        justify-content: center;
    }
}
</style>
