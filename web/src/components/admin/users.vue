<script setup>
import { computed, ref, onMounted, inject } from "vue";
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import { SECTIONS } from './ui/sections.js';
import { hueOf, initialsOf } from './ui/identity.js';

const apiUrl = inject('apiUrl');
const myUser = inject('myUser');

const section = SECTIONS.users;

const Users = ref({})
const Groups = ref({})
const Roles = ref({})

// Compte en cours de modification ou de suppression. `groups` est une copie de
// travail : les groupes ne sont enregistrés qu'à la validation.
const UserAction = ref({
    id: null,
    name: null,
    groups: []
})

const NewUser = ref({
    id: 0,
    name: null,
    type: 'local',
    password: null,
    groups: []
})

const usersList = computed(() =>
    Object.values(Users.value || {})
        .filter((user) => user && user.id !== undefined)
        .sort((a, b) => a.id - b.id)
);

const groupsList = computed(() =>
    Object.values(Groups.value || {})
        .filter((group) => group && group.id !== undefined)
        .sort((a, b) => a.id - b.id)
);

// Un compte GitLab apparaît à la première connexion, ou se déclare ici quand
// la création automatique du connecteur est désactivée ; son type ne se modifie
// pas ensuite.
const TYPES = {
    local: { labelKey: 'admin.users.local', icon: 'bi bi-person-lock', color: '59, 130, 246' },
    ldap: { labelKey: 'admin.users.ldap', icon: 'bi bi-diagram-3-fill', color: '139, 92, 246' },
    gitlab: { labelKey: 'admin.users.gitlab', icon: 'bi bi-gitlab', color: '245, 130, 32' },
};
const UNKNOWN_TYPE = { labelKey: '', icon: 'bi bi-person', color: '120, 130, 145' };

function typeOf(type) {
    return TYPES[type] || { ...UNKNOWN_TYPE, labelKey: type };
}

// Types proposés à la création et à la modification.
const CREATABLE_TYPES = [
    { value: 'local', hintKey: 'admin.users.localHint' },
    { value: 'ldap', hintKey: 'admin.users.ldapHint' },
];
// Types proposés à la création seulement.
const NEW_TYPES = [...CREATABLE_TYPES, { value: 'gitlab', hintKey: 'admin.users.gitlabHint' }];

const search = ref('');
// Filtre par type de compte ; vide = tous.
const typeFilter = ref('');

// Un bouton de filtre par type réellement présent, avec son effectif.
const typeFilters = computed(() => {
    const counts = {};
    for (const user of usersList.value) {
        counts[user.type] = (counts[user.type] || 0) + 1;
    }
    return Object.entries(counts).map(([type, count]) => ({ type, count }));
});

// La recherche porte sur le nom du compte et sur le nom de ses groupes.
const filteredUsers = computed(() => {
    const query = search.value.trim().toLowerCase();
    return usersList.value.filter((user) => {
        if (typeFilter.value && user.type !== typeFilter.value) {
            return false;
        }
        if (!query) {
            return true;
        }
        return `${user.name}`.toLowerCase().includes(query) ||
            userGroups(user.id).some((groupId) => getGroupName(groupId).toLowerCase().includes(query));
    });
});

const hasFilter = computed(() => Boolean(search.value.trim() || typeFilter.value));

function clearFilters() {
    search.value = '';
    typeFilter.value = '';
}

const isNewUserDuplicate = computed(() => checkUsername(NewUser.value.name));

const canCreateUser = computed(() => {
    const hasUsername = !!NewUser.value.name;
    const hasValidType = NEW_TYPES.some((option) => option.value === NewUser.value.type);
    const hasPasswordIfLocal = NewUser.value.type !== 'local' || !!NewUser.value.password;
    return hasUsername && hasValidType && hasPasswordIfLocal && !isNewUserDuplicate.value;
});

const fetchUsers = async () => {
    try {
        const response = await axios.get(`${apiUrl}/users`);
        Users.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch users', error);
    }
};

const fetchGroups = async () => {
    try {
        const response = await axios.get(`${apiUrl}/groups`);
        Groups.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch groups', error);
    }
};

const fetchUsersRoles = async () => {
    try {
        const response = await axios.get(`${apiUrl}/roles/users`);
        Roles.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch roles', error);
    }
};

const getGroupById = (groupId) => {
    if (!Groups.value) {
        return null;
    }
    return Groups.value[groupId] || groupsList.value.find((group) => group.id === groupId) || null;
};

const getGroupName = (groupId) => {
    const group = getGroupById(groupId);
    return group?.name || `#${groupId}`;
};

const userGroups = (userId) => Roles.value?.[userId] || [];

// Le compte « admin » garde ses groupes et ne se supprime pas ; personne ne
// modifie ses propres groupes.
const isBuiltinAdmin = (user) => user?.name === 'admin';
const isSelf = (user) => user?.id === myUser?.value?.id;

const openUpdateUser = (user) => {
    UserAction.value = {
        ...user,
        password: null,
        groups: [...userGroups(user.id)],
    };
};

const openDeleteUser = (user) => {
    UserAction.value = { ...user, groups: [] };
};

// toggleIn ajoute ou retire un groupe d'une sélection.
function toggleIn(target, groupId) {
    target.groups = target.groups.includes(groupId)
        ? target.groups.filter((id) => id !== groupId)
        : [...target.groups, groupId];
}

const resetNewUserForm = () => {
    NewUser.value = {
        id: 0,
        name: null,
        type: 'local',
        password: null,
        groups: []
    };
};

async function AddUser() {
    try {
        const response = await axios.post(`${apiUrl}/user`, NewUser.value);
        const createdUserId = response?.data?.id;

        if (createdUserId && NewUser.value.groups.length > 0) {
            await Promise.all(
                NewUser.value.groups.map((groupId) => RoleAdd(createdUserId, groupId))
            );
        }

        resetNewUserForm();
        await Promise.all([fetchUsers(), fetchUsersRoles()]);
    } catch (error) {
        console.log(error);
    }
}

// UserUpdate enregistre le compte puis l'écart entre ses groupes d'origine et
// la sélection de la fenêtre.
async function UserUpdate() {
    const { groups, ...user } = UserAction.value;
    try {
        await axios.put(`${apiUrl}/user/${user.id}`, user);

        if (!isBuiltinAdmin(user) && !isSelf(user)) {
            const before = userGroups(user.id);
            await Promise.all([
                ...groups.filter((id) => !before.includes(id)).map((id) => RoleAdd(user.id, id)),
                ...before.filter((id) => !groups.includes(id)).map((id) => RoleRemove(user.id, id)),
            ]);
        }

        await Promise.all([fetchUsers(), fetchUsersRoles()]);
    } catch (error) {
        console.log(error);
    }
}

async function RemoveUser(id) {
    try {
        await axios.delete(`${apiUrl}/user/${id}`);
        await fetchUsers();
    } catch (error) {
        console.log(error);
    }
}
function RoleAdd(uid, gid) {
    return axios.post(`${apiUrl}/roles`, {
        "user": uid,
        "group": gid
    })
        .catch(function (error) {
            console.log(error);
        });
}

function RoleRemove(uid, gid) {
    return axios.delete(`${apiUrl}/roles/user/${uid}/group/${gid}`)
        .catch(function (error) {
            console.log(error);
        });
}

function checkUsername(targetName) {
    if (!targetName || !Users.value) {
        return false;
    }

    const foundItem = Object.values(Users.value)
        .filter((item) => item.id !== 0)
        .find((item) => item.name === targetName);

    return !!foundItem;
}

onMounted(() => {
    fetchUsersRoles();
    fetchGroups();
    fetchUsers();
});
</script>

<template>
    <AdminPage :title="$t('admin.users.header')" :subtitle="$t('admin.users.subtitle')" :icon="section.icon"
        :color="section.color">
        <template #side>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ usersList.length }}</span>
                <span class="adm-stat-label">{{ $t('admin.users.total') }}</span>
            </div>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ groupsList.length }}</span>
                <span class="adm-stat-label">{{ $t('admin.users.groups') }}</span>
            </div>
            <button type="button" class="adm-btn is-primary" data-bs-toggle="modal" data-bs-target="#CreateUser">
                <i class="bi bi-person-plus-fill"></i>{{ $t('admin.users.new') }}
            </button>
        </template>

        <AdminCard flush>
            <template #tools>
                <div class="adm-search">
                    <i class="bi bi-search" aria-hidden="true"></i>
                    <input type="search" v-model="search" :placeholder="$t('admin.users.search')"
                        :aria-label="$t('admin.users.search')">
                </div>
                <div v-if="typeFilters.length > 1" class="adm-filters" role="group"
                    :aria-label="$t('admin.users.type')">
                    <button type="button" :class="{ 'is-active': typeFilter === '' }" @click="typeFilter = ''">
                        {{ $t('admin.users.all') }}
                        <span class="adm-count">{{ usersList.length }}</span>
                    </button>
                    <button v-for="filter in typeFilters" :key="filter.type" type="button"
                        :class="{ 'is-active': typeFilter === filter.type }" @click="typeFilter = filter.type">
                        {{ $t(typeOf(filter.type).labelKey) }}
                        <span class="adm-count">{{ filter.count }}</span>
                    </button>
                </div>
            </template>

            <div v-if="filteredUsers.length === 0" class="adm-empty">
                <span class="adm-empty-icon"><i class="bi bi-person-x" aria-hidden="true"></i></span>
                <p class="adm-empty-title">
                    {{ hasFilter ? $t('admin.users.noresult') : $t('admin.users.empty') }}
                </p>
                <button v-if="hasFilter" type="button" class="adm-btn is-soft mt-2" @click="clearFilters">
                    <i class="bi bi-x-lg"></i>{{ $t('admin.users.all') }}
                </button>
            </div>

            <div v-else class="adm-table-wrap">
                <table class="adm-table">
                    <thead>
                        <tr>
                            <th scope="col">{{ $t('admin.users.user') }}</th>
                            <th scope="col">{{ $t('admin.users.type') }}</th>
                            <th scope="col">{{ $t('admin.users.groups') }}</th>
                            <th scope="col" class="is-end">{{ $t('admin.users.actions') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="user in filteredUsers" :key="user.id">
                            <td>
                                <div class="adm-identity">
                                    <span class="adm-avatar" :style="{ '--adm-h': hueOf(user.name) }"
                                        aria-hidden="true">{{ initialsOf(user.name) }}</span>
                                    <div class="min-w-0">
                                        <span class="adm-identity-name">
                                            {{ user.name }}
                                            <span v-if="isSelf(user)" class="adm-pill ms-1">
                                                {{ $t('admin.users.you') }}
                                            </span>
                                        </span>
                                        <span class="adm-identity-meta">ID {{ user.id }}</span>
                                    </div>
                                </div>
                            </td>
                            <td>
                                <span class="adm-pill" :style="{ '--adm-c': typeOf(user.type).color }">
                                    <i :class="typeOf(user.type).icon" aria-hidden="true"></i>
                                    {{ $t(typeOf(user.type).labelKey) }}
                                </span>
                            </td>
                            <td>
                                <div v-if="userGroups(user.id).length" class="adm-chips">
                                    <span v-for="groupId in userGroups(user.id)" :key="groupId" class="adm-chip"
                                        :style="{ '--adm-h': hueOf(getGroupName(groupId)) }">
                                        {{ getGroupName(groupId) }}
                                    </span>
                                </div>
                                <span v-else class="adm-none">{{ $t('admin.users.nogroup') }}</span>
                            </td>
                            <td class="is-end">
                                <div class="adm-row-actions">
                                    <button type="button" class="adm-action" :title="$t('admin.users.edituser')"
                                        :aria-label="$t('admin.users.edituser')" @click="openUpdateUser(user)"
                                        data-bs-toggle="modal" data-bs-target="#UpdateUser">
                                        <i class="bi bi-pencil"></i>
                                    </button>
                                    <button v-if="!isBuiltinAdmin(user)" type="button" class="adm-action is-danger"
                                        :title="$t('admin.users.deleteuser')"
                                        :aria-label="$t('admin.users.deleteuser')" @click="openDeleteUser(user)"
                                        data-bs-toggle="modal" data-bs-target="#DeleteUser">
                                        <i class="bi bi-trash3"></i>
                                    </button>
                                </div>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </AdminCard>
    </AdminPage>

    <!-- Création -->
    <div class="modal fade adm-modal" id="CreateUser" tabindex="-1" aria-labelledby="CreateUserLabel"
        aria-hidden="true" :style="{ '--adm-c': section.color }">
        <div class="modal-dialog modal-dialog-centered">
            <form class="modal-content" @submit.prevent>
                <div class="modal-header">
                    <span class="adm-modal-icon"><i class="bi bi-person-plus-fill" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="CreateUserLabel">{{ $t('admin.users.new') }}</h2>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <div class="adm-field">
                        <label class="adm-label" for="NewUserName">{{ $t('global.username') }}</label>
                        <input id="NewUserName" type="text" class="adm-input"
                            :class="{ 'is-invalid': isNewUserDuplicate }" autocomplete="off" v-model="NewUser.name">
                        <p v-if="isNewUserDuplicate" class="adm-error">{{ $t('admin.users.usernameexists') }}</p>
                    </div>

                    <div class="adm-field">
                        <span class="adm-label">{{ $t('admin.users.type') }}</span>
                        <div class="adm-options">
                            <label v-for="option in NEW_TYPES" :key="option.value" class="adm-option"
                                :class="{ 'is-active': NewUser.type === option.value }"
                                :style="{ '--adm-c': typeOf(option.value).color }">
                                <input type="radio" name="NewUserType" :value="option.value" v-model="NewUser.type">
                                <i :class="typeOf(option.value).icon" aria-hidden="true"></i>
                                <span>
                                    <strong>{{ $t(typeOf(option.value).labelKey) }}</strong>
                                    <small>{{ $t(option.hintKey) }}</small>
                                </span>
                            </label>
                        </div>
                    </div>

                    <div v-if="NewUser.type === 'local'" class="adm-field">
                        <label class="adm-label" for="NewUserPassword">{{ $t('global.password') }}</label>
                        <input id="NewUserPassword" type="password" class="adm-input" autocomplete="new-password"
                            v-model="NewUser.password">
                    </div>

                    <div v-if="groupsList.length" class="adm-field">
                        <span class="adm-label">{{ $t('admin.users.groups') }}</span>
                        <div class="adm-toggles">
                            <button v-for="group in groupsList" :key="group.id" type="button" class="adm-toggle"
                                :class="{ 'is-active': NewUser.groups.includes(group.id) }"
                                :style="{ '--adm-h': hueOf(group.name) }"
                                :aria-pressed="NewUser.groups.includes(group.id)" @click="toggleIn(NewUser, group.id)">
                                <i :class="NewUser.groups.includes(group.id) ? 'bi bi-check-circle-fill' : 'bi bi-circle'"
                                    aria-hidden="true"></i>
                                {{ group.name }}
                            </button>
                        </div>
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" :disabled="!canCreateUser" @click="AddUser()"
                        data-bs-dismiss="modal">
                        <i class="bi bi-person-plus-fill"></i>{{ $t('admin.users.adduser') }}
                    </button>
                </div>
            </form>
        </div>
    </div>

    <!-- Modification : profil, mot de passe et groupes dans la même fenêtre -->
    <div class="modal fade adm-modal" id="UpdateUser" tabindex="-1" aria-labelledby="UpdateUserLabel"
        aria-hidden="true" :style="{ '--adm-c': section.color }">
        <div class="modal-dialog modal-dialog-centered">
            <form class="modal-content" @submit.prevent>
                <div class="modal-header">
                    <span class="adm-avatar" :style="{ '--adm-h': hueOf(UserAction.name) }" aria-hidden="true">
                        {{ initialsOf(UserAction.name) }}
                    </span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="UpdateUserLabel">{{ $t('admin.users.edituser') }}</h2>
                        <p class="adm-modal-sub">{{ UserAction.name }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <template v-if="UserAction.id != 1">
                        <div class="adm-field">
                            <label class="adm-label" for="EditUserName">{{ $t('global.username') }}</label>
                            <input id="EditUserName" type="text" class="adm-input" autocomplete="off"
                                v-model="UserAction.name">
                        </div>

                        <div class="adm-field">
                            <span class="adm-label">{{ $t('admin.users.type') }}</span>
                            <div v-if="UserAction.type !== 'gitlab'" class="adm-options">
                                <label v-for="option in CREATABLE_TYPES" :key="option.value" class="adm-option"
                                    :class="{ 'is-active': UserAction.type === option.value }"
                                    :style="{ '--adm-c': typeOf(option.value).color }">
                                    <input type="radio" name="EditUserType" :value="option.value"
                                        v-model="UserAction.type">
                                    <i :class="typeOf(option.value).icon" aria-hidden="true"></i>
                                    <span>
                                        <strong>{{ $t(typeOf(option.value).labelKey) }}</strong>
                                        <small>{{ $t(option.hintKey) }}</small>
                                    </span>
                                </label>
                            </div>
                            <p v-else class="adm-note" :style="{ '--adm-c': typeOf('gitlab').color }">
                                <i class="bi bi-gitlab" aria-hidden="true"></i>
                                <span>{{ $t('admin.users.externalhint') }}</span>
                            </p>
                        </div>
                    </template>

                    <div v-if="UserAction.type == 'local'" class="adm-field">
                        <label class="adm-label" for="EditUserPassword">{{ $t('global.password') }}</label>
                        <input id="EditUserPassword" type="password" class="adm-input" autocomplete="new-password"
                            v-model="UserAction.password">
                        <p class="adm-help">{{ $t('admin.users.passwordKeep') }}</p>
                    </div>

                    <div v-if="!isBuiltinAdmin(UserAction) && groupsList.length" class="adm-field">
                        <span class="adm-label">{{ $t('admin.users.groups') }}</span>
                        <div class="adm-toggles">
                            <button v-for="group in groupsList" :key="group.id" type="button" class="adm-toggle"
                                :class="{ 'is-active': UserAction.groups.includes(group.id) }"
                                :style="{ '--adm-h': hueOf(group.name) }" :disabled="isSelf(UserAction)"
                                :aria-pressed="UserAction.groups.includes(group.id)"
                                @click="toggleIn(UserAction, group.id)">
                                <i :class="UserAction.groups.includes(group.id) ? 'bi bi-check-circle-fill' : 'bi bi-circle'"
                                    aria-hidden="true"></i>
                                {{ group.name }}
                            </button>
                        </div>
                        <p v-if="isSelf(UserAction)" class="adm-help">{{ $t('admin.users.groupsSelf') }}</p>
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" @click="UserUpdate()" data-bs-dismiss="modal">
                        <i class="bi bi-check-lg"></i>{{ $t('global.apply') }}
                    </button>
                </div>
            </form>
        </div>
    </div>

    <!-- Suppression -->
    <div class="modal fade adm-modal is-danger" id="DeleteUser" tabindex="-1" aria-labelledby="DeleteUserLabel"
        aria-hidden="true">
        <div class="modal-dialog modal-dialog-centered">
            <div class="modal-content">
                <div class="modal-header">
                    <span class="adm-modal-icon"><i class="bi bi-trash3-fill" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="DeleteUserLabel">{{ $t('admin.users.deleteuser') }}</h2>
                        <p class="adm-modal-sub">{{ UserAction.name }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <p class="mb-0">{{ $t('admin.users.askdelete') }} <strong>{{ UserAction.name }}</strong> ?</p>
                    <p class="adm-note">
                        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                        <span>{{ $t('admin.users.deleteWarning') }}</span>
                    </p>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-danger" @click="RemoveUser(UserAction.id)"
                        data-bs-dismiss="modal">
                        <i class="bi bi-trash3"></i>{{ $t('admin.users.deleteuser') }}
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
