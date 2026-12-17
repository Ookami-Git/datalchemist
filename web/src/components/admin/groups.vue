<script setup>
import { computed, ref, onMounted, inject } from "vue";
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import { SECTIONS } from './ui/sections.js';
import { hueOf, initialsOf } from './ui/identity.js';

const apiUrl = inject('apiUrl');

const section = SECTIONS.groups;
// Fournisseurs externes capables d'alimenter un groupe local.
const PROVIDERS = {
    gitlab: { icon: 'bi bi-gitlab', color: '245, 130, 32' },
    ldap: { icon: 'bi bi-diagram-3-fill', color: '139, 92, 246' },
};

const Groups = ref({})

const GroupAction = ref({
    id: null,
    name: null,
    description: null
})

const NewGroup = ref({
    id: 0,
    name: null,
    description: null
})

// Liens vers les groupes GitLab ou LDAP. Ils n'ajoutent pas de groupe : ils
// disent quel groupe local un groupe externe alimente, et servent de liste
// d'autorisation à la connexion.
const Links = ref([])
const LinkTarget = ref(null)
const LinkProvider = ref('gitlab')
const NewLink = ref({ external_id: '', external_path: '' })
const linkError = ref('')
const gitlabConfigured = ref(true)
// Tant que la connexion GitLab est inactive, la page n'en montre rien.
const gitlabEnabled = ref(false)
const ldapEnabled = ref(false)

const enabledProviders = computed(() => [
    gitlabEnabled.value && 'gitlab',
    ldapEnabled.value && 'ldap',
].filter(Boolean));

// Seuls les liens d'un fournisseur actif s'affichent.
const visibleLinks = computed(() =>
    Links.value.filter((link) => enabledProviders.value.includes(link.connector))
);

const groupsList = computed(() =>
    Object.values(Groups.value || {})
        .filter((group) => group && group.id !== undefined)
        .sort((a, b) => a.id - b.id)
);

// Appartenances (utilisateur → groupes), pour afficher l'effectif de chaque
// groupe.
const Roles = ref({})

const memberCount = computed(() => {
    const counts = {};
    for (const groupIds of Object.values(Roles.value || {})) {
        for (const groupId of groupIds || []) {
            counts[groupId] = (counts[groupId] || 0) + 1;
        }
    }
    return counts;
});

const search = ref('');

// La recherche porte sur le nom et la description du groupe.
const filteredGroups = computed(() => {
    const query = search.value.trim().toLowerCase();
    if (!query) {
        return groupsList.value;
    }
    return groupsList.value.filter((group) =>
        `${group.name} ${group.description || ''}`.toLowerCase().includes(query)
    );
});

const linksByGroup = computed(() => {
    const grouped = {};
    for (const link of visibleLinks.value) {
        (grouped[link.gid] = grouped[link.gid] || []).push(link);
    }
    return grouped;
});

// targetLinks suit la liste rechargée : le modal reste à jour après un ajout
// ou une suppression sans être refermé.
const targetLinks = computed(() =>
    LinkTarget.value
        ? (linksByGroup.value[LinkTarget.value.id] || []).filter((link) => link.connector === LinkProvider.value)
        : []
);

const canAddLink = computed(() =>
    Boolean(NewLink.value.external_id.trim() || NewLink.value.external_path.trim())
);

// Textes du modal : ceux de GitLab sont à la racine, ceux de LDAP sous `ldap`.
function linkText(key) {
    return LinkProvider.value === 'ldap' ? `admin.groups.links.ldap.${key}` : `admin.groups.links.${key}`;
}

function linkLabel(link) {
    return link.external_path || `#${link.external_id}`;
}


const isNewGroupDuplicate = computed(() => checkGroupname(NewGroup.value.name));

const canCreateGroup = computed(() => !!NewGroup.value.name && !isNewGroupDuplicate.value);

const fetchGroups = async () => {
    try {
        const response = await axios.get(`${apiUrl}/groups`);
        Groups.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch groups', error);
    }
};

const fetchRoles = async () => {
    try {
        const response = await axios.get(`${apiUrl}/roles/users`);
        Roles.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch roles', error);
    }
};

const fetchLinks = async () => {
    try {
        const responses = await Promise.all(Object.keys(PROVIDERS).map((connector) =>
            axios.get(`${apiUrl}/group/links`, { params: { connector } })
        ));
        Links.value = responses.flatMap((response) => response.data || []);
    } catch (error) {
        console.error('Failed to fetch group links', error);
    }
};

const fetchGitlabConnector = async () => {
    try {
        const response = await axios.get(`${apiUrl}/connector/gitlab`);
        gitlabConfigured.value = Boolean(response.data?.status?.configured);
        gitlabEnabled.value = Boolean(response.data?.status?.enabled);
    } catch (error) {
        console.error('Failed to read the gitlab connector', error);
    }
};

const fetchLdapConnector = async () => {
    try {
        const response = await axios.get(`${apiUrl}/parameters/admin`);
        ldapEnabled.value = response.data?.ldap === true || response.data?.ldap === 'true';
    } catch (error) {
        console.error('Failed to read the ldap connector', error);
    }
};

function openGroupLinks(group, provider) {
    LinkTarget.value = group;
    LinkProvider.value = provider;
    NewLink.value = { external_id: '', external_path: '' };
    linkError.value = '';
}

async function AddLink() {
    if (!LinkTarget.value || !canAddLink.value) {
        return;
    }
    linkError.value = '';
    try {
        await axios.post(`${apiUrl}/group/${LinkTarget.value.id}/links`, {
            external_id: NewLink.value.external_id.trim(),
            external_path: NewLink.value.external_path.trim(),
        }, { params: { connector: LinkProvider.value } });
        NewLink.value = { external_id: '', external_path: '' };
        await fetchLinks();
    } catch (error) {
        linkError.value = error?.response?.data?.error || error?.message || '';
    }
}

async function RemoveLink(link) {
    linkError.value = '';
    try {
        await axios.delete(`${apiUrl}/group/${link.gid}/links/${link.id}`, { params: { connector: link.connector } });
        await fetchLinks();
    } catch (error) {
        linkError.value = error?.response?.data?.error || error?.message || '';
    }
}

function resetNewGroupForm() {
    NewGroup.value = {
        id: 0,
        name: null,
        description: null
    };
}

function openUpdateGroup(group) {
    GroupAction.value = Object.assign({}, group);
}

function openDeleteGroup(group) {
    GroupAction.value = Object.assign({}, group);
}

async function AddGroup() {
    try {
        await axios.post(`${apiUrl}/group`, NewGroup.value);
        resetNewGroupForm();
        await fetchGroups();
    } catch (error) {
        console.log(error);
    }
}

async function UpdateGroup() {
    try {
        await axios.put(`${apiUrl}/group/${GroupAction.value.id}`, GroupAction.value);
        await fetchGroups();
    } catch (error) {
        console.log(error);
    }
}

async function RemoveGroup(id) {
    try {
        await axios.delete(`${apiUrl}/group/${id}`);
        await fetchGroups();
        await fetchLinks();
        await fetchRoles();
    } catch (error) {
        console.log(error);
    }
}

function checkGroupname(targetName) {
    if (!targetName || !Groups.value) {
        return false;
    }

    const foundItem = Object.values(Groups.value)
        .filter((item) => item.id !== 0)
        .find((item) => item.name === targetName);

    return !!foundItem;
}

onMounted(() => {
    fetchGroups();
    fetchRoles();
    fetchLinks();
    fetchGitlabConnector();
    fetchLdapConnector();
});
</script>

<template>
    <AdminPage :title="$t('admin.groups.header')" :subtitle="$t('admin.groups.subtitle')" :icon="section.icon"
        :color="section.color">
        <template #side>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ groupsList.length }}</span>
                <span class="adm-stat-label">{{ $t('admin.groups.total') }}</span>
            </div>
            <div v-if="enabledProviders.length" class="adm-stat">
                <span class="adm-stat-value">{{ visibleLinks.length }}</span>
                <span class="adm-stat-label">{{ $t('admin.groups.links.column') }}</span>
            </div>
            <button type="button" class="adm-btn is-primary" data-bs-toggle="modal" data-bs-target="#CreateGroup">
                <i class="bi bi-plus-lg"></i>{{ $t('admin.groups.new') }}
            </button>
        </template>

        <AdminCard flush>
            <template #tools>
                <div class="adm-search">
                    <i class="bi bi-search" aria-hidden="true"></i>
                    <input type="search" v-model="search" :placeholder="$t('admin.groups.search')"
                        :aria-label="$t('admin.groups.search')">
                </div>
            </template>

            <div v-if="filteredGroups.length === 0" class="adm-empty">
                <span class="adm-empty-icon"><i class="bi bi-collection" aria-hidden="true"></i></span>
                <p class="adm-empty-title">
                    {{ search ? $t('admin.groups.noresult') : $t('admin.groups.empty') }}
                </p>
            </div>

            <div v-else class="adm-table-wrap">
                <table class="adm-table">
                    <thead>
                        <tr>
                            <th scope="col">{{ $t('admin.groups.name') }}</th>
                            <th scope="col">{{ $t('admin.groups.description') }}</th>
                            <th scope="col">{{ $t('admin.groups.members') }}</th>
                            <th v-if="enabledProviders.length" scope="col">{{ $t('admin.groups.links.column') }}</th>
                            <th scope="col" class="is-end">{{ $t('admin.users.actions') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="group in filteredGroups" :key="group.id">
                            <td>
                                <div class="adm-identity">
                                    <span class="adm-avatar is-square" :style="{ '--adm-h': hueOf(group.name) }"
                                        aria-hidden="true">{{ initialsOf(group.name) }}</span>
                                    <div class="min-w-0">
                                        <span class="adm-identity-name">{{ group.name }}</span>
                                        <span class="adm-identity-meta">ID {{ group.id }}</span>
                                    </div>
                                </div>
                            </td>
                            <td>
                                <span v-if="group.description">{{ group.description }}</span>
                                <span v-else class="adm-none">—</span>
                            </td>
                            <td>
                                <span class="adm-pill">
                                    <i class="bi bi-people-fill" aria-hidden="true"></i>{{ memberCount[group.id] || 0 }}
                                </span>
                            </td>
                            <td v-if="enabledProviders.length">
                                <div v-if="(linksByGroup[group.id] || []).length" class="adm-chips">
                                    <span v-for="link in linksByGroup[group.id]" :key="link.id" class="adm-pill"
                                        :style="{ '--adm-c': PROVIDERS[link.connector].color }">
                                        <i :class="PROVIDERS[link.connector].icon" aria-hidden="true"></i>{{ linkLabel(link) }}
                                    </span>
                                </div>
                                <span v-else class="adm-none">—</span>
                            </td>
                            <td class="is-end">
                                <div class="adm-row-actions">
                                    <button v-for="provider in enabledProviders" :key="provider" type="button"
                                        class="adm-action" :style="{ '--adm-c': PROVIDERS[provider].color }"
                                        :title="$t(provider === 'ldap' ? 'admin.groups.links.ldap.manage' : 'admin.groups.links.manage')"
                                        :aria-label="$t(provider === 'ldap' ? 'admin.groups.links.ldap.manage' : 'admin.groups.links.manage')"
                                        @click="openGroupLinks(group, provider)" data-bs-toggle="modal"
                                        data-bs-target="#GroupLinks">
                                        <i :class="PROVIDERS[provider].icon"></i>
                                    </button>
                                    <button v-if="group.id !== 1" type="button" class="adm-action"
                                        :title="$t('admin.groups.editgroup')"
                                        :aria-label="$t('admin.groups.editgroup')" @click="openUpdateGroup(group)"
                                        data-bs-toggle="modal" data-bs-target="#UpdateGroup">
                                        <i class="bi bi-pencil"></i>
                                    </button>
                                    <button v-if="group.name !== 'admin'" type="button" class="adm-action is-danger"
                                        :title="$t('admin.groups.deletegroup')"
                                        :aria-label="$t('admin.groups.deletegroup')" @click="openDeleteGroup(group)"
                                        data-bs-toggle="modal" data-bs-target="#DeleteGroup">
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
    <div class="modal fade adm-modal" id="CreateGroup" tabindex="-1" aria-labelledby="CreateGroupLabel"
        aria-hidden="true" :style="{ '--adm-c': section.color }">
        <div class="modal-dialog modal-dialog-centered">
            <form class="modal-content" @submit.prevent>
                <div class="modal-header">
                    <span class="adm-modal-icon"><i class="bi bi-collection-fill" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="CreateGroupLabel">{{ $t('admin.groups.new') }}</h2>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <div class="adm-field">
                        <label class="adm-label" for="NewGroupName">{{ $t('admin.groups.name') }}</label>
                        <input id="NewGroupName" type="text" class="adm-input"
                            :class="{ 'is-invalid': isNewGroupDuplicate }" autocomplete="off" v-model="NewGroup.name">
                        <p v-if="isNewGroupDuplicate" class="adm-error">{{ $t('admin.groups.nameexists') }}</p>
                    </div>
                    <div class="adm-field">
                        <label class="adm-label" for="NewGroupDescription">{{ $t('admin.groups.description') }}</label>
                        <input id="NewGroupDescription" type="text" class="adm-input" autocomplete="off"
                            v-model="NewGroup.description">
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" :disabled="!canCreateGroup" @click="AddGroup()"
                        data-bs-dismiss="modal">
                        <i class="bi bi-plus-lg"></i>{{ $t('admin.groups.addgroup') }}
                    </button>
                </div>
            </form>
        </div>
    </div>

    <!-- Modification -->
    <div class="modal fade adm-modal" id="UpdateGroup" tabindex="-1" aria-labelledby="UpdateGroupLabel"
        aria-hidden="true" :style="{ '--adm-c': section.color }">
        <div class="modal-dialog modal-dialog-centered">
            <form class="modal-content" @submit.prevent>
                <div class="modal-header">
                    <span class="adm-avatar is-square" :style="{ '--adm-h': hueOf(GroupAction.name) }"
                        aria-hidden="true">{{ initialsOf(GroupAction.name) }}</span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="UpdateGroupLabel">{{ $t('admin.groups.editgroup') }}</h2>
                        <p class="adm-modal-sub">ID {{ GroupAction.id }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <div class="adm-field">
                        <label class="adm-label" for="groupName">{{ $t('admin.groups.name') }}</label>
                        <input type="text" class="adm-input" id="groupName" autocomplete="off"
                            v-model="GroupAction.name">
                    </div>
                    <div class="adm-field">
                        <label class="adm-label" for="groupDescription">{{ $t('admin.groups.description') }}</label>
                        <input type="text" class="adm-input" id="groupDescription" autocomplete="off"
                            v-model="GroupAction.description">
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-primary" @click="UpdateGroup()" data-bs-dismiss="modal">
                        <i class="bi bi-check-lg"></i>{{ $t('global.apply') }}
                    </button>
                </div>
            </form>
        </div>
    </div>

    <!-- Suppression -->
    <div class="modal fade adm-modal is-danger" id="DeleteGroup" tabindex="-1" aria-labelledby="DeleteGroupLabel"
        aria-hidden="true">
        <div class="modal-dialog modal-dialog-centered">
            <div class="modal-content">
                <div class="modal-header">
                    <span class="adm-modal-icon"><i class="bi bi-trash3-fill" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="DeleteGroupLabel">{{ $t('admin.groups.deletegroup') }}</h2>
                        <p class="adm-modal-sub">{{ GroupAction.name }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <p class="mb-0">{{ $t('admin.groups.askdelete') }} <strong>{{ GroupAction.name }}</strong> ?</p>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.cancel') }}
                    </button>
                    <button type="button" class="adm-btn is-danger" @click="RemoveGroup(GroupAction.id)"
                        data-bs-dismiss="modal">
                        <i class="bi bi-trash3"></i>{{ $t('admin.groups.deletegroup') }}
                    </button>
                </div>
            </div>
        </div>
    </div>

    <!-- Liens GitLab ou LDAP -->
    <div class="modal fade adm-modal" id="GroupLinks" tabindex="-1" aria-labelledby="GroupLinksLabel"
        aria-hidden="true" :style="{ '--adm-c': PROVIDERS[LinkProvider].color }">
        <div class="modal-dialog modal-lg modal-dialog-centered">
            <form v-if="LinkTarget" class="modal-content" @submit.prevent="AddLink()">
                <div class="modal-header">
                    <span class="adm-modal-icon"><i :class="PROVIDERS[LinkProvider].icon" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="GroupLinksLabel">{{ $t(linkText('title')) }}</h2>
                        <p class="adm-modal-sub">{{ LinkTarget.name }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <p class="adm-help">{{ $t(linkText('intro')) }}</p>

                    <p v-if="LinkProvider === 'gitlab' && !gitlabConfigured" class="adm-note" style="--adm-c: 245, 158, 11">
                        <i class="bi bi-exclamation-triangle-fill" aria-hidden="true"></i>
                        <span>{{ $t('admin.groups.links.notConfigured') }}</span>
                    </p>

                    <ul v-if="targetLinks.length" class="adm-rows">
                        <li v-for="link in targetLinks" :key="link.id" class="adm-row">
                            <div class="adm-row-main">
                                <i :class="[PROVIDERS[LinkProvider].icon, 'me-2']" aria-hidden="true"></i>
                                <span v-if="link.external_path" class="adm-mono">{{ link.external_path }}</span>
                                <span v-if="link.external_id" class="adm-pill ms-2">
                                    {{ $t('admin.groups.links.id') }} {{ link.external_id }}
                                </span>
                            </div>
                            <button type="button" class="adm-action is-danger"
                                :title="$t('admin.groups.links.remove')"
                                :aria-label="$t('admin.groups.links.remove')" @click="RemoveLink(link)">
                                <i class="bi bi-trash3"></i>
                            </button>
                        </li>
                    </ul>
                    <p v-else class="adm-none mb-0">{{ $t(linkText('none')) }}</p>

                    <p class="adm-subtitle">{{ $t(linkText('manage')) }}</p>
                    <div v-if="LinkProvider === 'ldap'" class="adm-field">
                        <label class="adm-label" for="NewLinkDn">{{ $t('admin.groups.links.ldap.dn') }}</label>
                        <input id="NewLinkDn" type="text" class="adm-input" v-model="NewLink.external_path"
                            placeholder="cn=team,ou=groups,dc=example,dc=com">
                        <p class="adm-help">{{ $t('admin.groups.links.ldap.dnHelp') }}</p>
                    </div>
                    <div v-else class="adm-form-row">
                        <div class="adm-field">
                            <label class="adm-label" for="NewLinkPath">{{ $t('admin.groups.links.path') }}</label>
                            <input id="NewLinkPath" type="text" class="adm-input" v-model="NewLink.external_path"
                                :placeholder="$t('admin.groups.links.pathPlaceholder')">
                            <p class="adm-help">{{ $t('admin.groups.links.pathHelp') }}</p>
                        </div>
                        <div class="adm-field">
                            <label class="adm-label" for="NewLinkId">{{ $t('admin.groups.links.gitlabId') }}</label>
                            <input id="NewLinkId" type="text" class="adm-input" v-model="NewLink.external_id"
                                :placeholder="$t('admin.groups.links.gitlabIdPlaceholder')">
                            <p class="adm-help">{{ $t('admin.groups.links.gitlabIdHelp') }}</p>
                        </div>
                    </div>

                    <p v-if="linkError" class="adm-error">{{ linkError }}</p>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-plain" data-bs-dismiss="modal">
                        {{ $t('global.close') }}
                    </button>
                    <button type="submit" class="adm-btn is-primary" :disabled="!canAddLink">
                        <i class="bi bi-plus-lg"></i>{{ $t('global.add') }}
                    </button>
                </div>
            </form>
        </div>
    </div>
</template>
