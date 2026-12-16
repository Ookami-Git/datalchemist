<script setup>
import { computed, ref, onMounted, inject } from "vue";
import axios from 'axios';
import AdminPage from './ui/AdminPage.vue';
import AdminCard from './ui/AdminCard.vue';
import { SECTIONS } from './ui/sections.js';
import { hueOf } from './ui/identity.js';

const apiUrl = inject('apiUrl');

const section = SECTIONS.acl;

const Views = ref({})
const Groups = ref({})
const Acls = ref({ views: {} })
const ViewAction = ref(null)

const viewsList = computed(() =>
    Object.values(Views.value || {})
        .filter((view) => view && view.id !== undefined)
        .sort((a, b) => a.id - b.id)
);

const groupsList = computed(() =>
    Object.values(Groups.value || {})
        .filter((group) => group && group.id !== undefined)
        .sort((a, b) => a.id - b.id)
);

const totalViews = computed(() => viewsList.value.length);
const protectedViews = computed(() => viewsList.value.filter((view) => view.protected).length);

const search = ref('');
// Filtre par état : '' (toutes), 'protected' ou 'public'.
const statusFilter = ref('');

const statusFilters = computed(() => [
    { id: '', labelKey: 'admin.acl.all', count: totalViews.value },
    { id: 'protected', labelKey: 'admin.acl.protectedcount', count: protectedViews.value },
    { id: 'public', labelKey: 'admin.acl.publiccount', count: totalViews.value - protectedViews.value },
]);

const filteredViews = computed(() => {
    const query = search.value.trim().toLowerCase();
    return viewsList.value.filter((view) => {
        if (statusFilter.value && (statusFilter.value === 'protected') !== Boolean(view.protected)) {
            return false;
        }
        return !query || `${view.name}`.toLowerCase().includes(query);
    });
});

const getAclGroupIds = (viewId) => {
    const aclView = Acls.value?.views?.[viewId];
    if (!aclView || !Array.isArray(aclView.allow_gid)) {
        return [];
    }
    return aclView.allow_gid;
};

const getGroupName = (groupId) => {
    const byMap = Groups.value?.[groupId];
    if (byMap?.name) {
        return byMap.name;
    }

    const byList = groupsList.value.find((group) => group.id === groupId);
    return byList?.name || `#${groupId}`;
};

const isGroupAllowed = (viewId, groupId) => getAclGroupIds(viewId).includes(groupId);

const fetchViews = async () => {
    try {
        const response = await axios.get(`${apiUrl}/views`);
        Views.value = response.data || {};
    } catch (error) {
        console.error('Failed to fetch views', error);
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

const fetchAcls = async () => {
    try {
        const response = await axios.get(`${apiUrl}/acl`);
        Acls.value = response.data || { views: {} };
    } catch (error) {
        console.error('Failed to fetch ACL entries', error);
    }
};

const openAclModal = (view) => {
    ViewAction.value = view;
};

const toggleGroup = async (groupId) => {
    if (!ViewAction.value) {
        return;
    }

    const viewId = ViewAction.value.id;
    if (isGroupAllowed(viewId, groupId)) {
        await RemoveAcl(viewId, groupId);
    } else {
        await AddAcl(viewId, groupId);
    }
};

async function AddAcl(vid, gid) {
    try {
        await axios.post(`${apiUrl}/acl`, {
            "view": vid,
            "gid": gid
        });
        await fetchAcls();
    } catch (error) {
        console.error('Failed to add ACL entry', error);
    }
}

async function RemoveAcl(vid, gid) {
    try {
        await axios.delete(`${apiUrl}/acl/view/${vid}/group/${gid}`);
        await fetchAcls();
    } catch (error) {
        console.error('Failed to remove ACL entry', error);
    }
}

async function ToggleProtection(view, event) {
    if (!view) {
        return;
    }

    const nextProtectedState = !view.protected;
    try {
        await axios.post(`${apiUrl}/view`, {
            ...view,
            protected: nextProtectedState,
        });
        view.protected = nextProtectedState;
    } catch (error) {
        console.error('Failed to toggle protection', error);
        // L'interrupteur a déjà basculé à l'écran : il revient à l'état réel.
        if (event?.target) {
            event.target.checked = Boolean(view.protected);
        }
    }
}

onMounted(async () => {
    await Promise.all([fetchAcls(), fetchGroups(), fetchViews()]);
});
</script>

<template>
    <AdminPage :title="$t('admin.acl.header')" :subtitle="$t('admin.acl.subtitle')" :icon="section.icon"
        :color="section.color">
        <template #side>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ totalViews }}</span>
                <span class="adm-stat-label">{{ $t('admin.acl.total') }}</span>
            </div>
            <div class="adm-stat">
                <span class="adm-stat-value">{{ protectedViews }}</span>
                <span class="adm-stat-label">{{ $t('admin.acl.protectedcount') }}</span>
            </div>
        </template>

        <AdminCard flush>
            <template #tools>
                <div class="adm-search">
                    <i class="bi bi-search" aria-hidden="true"></i>
                    <input type="search" v-model="search" :placeholder="$t('admin.acl.search')"
                        :aria-label="$t('admin.acl.search')">
                </div>
                <div class="adm-filters" role="group" :aria-label="$t('admin.acl.status')">
                    <button v-for="filter in statusFilters" :key="filter.id" type="button"
                        :class="{ 'is-active': statusFilter === filter.id }" @click="statusFilter = filter.id">
                        {{ $t(filter.labelKey) }}
                        <span class="adm-count">{{ filter.count }}</span>
                    </button>
                </div>
            </template>

            <div v-if="filteredViews.length === 0" class="adm-empty">
                <span class="adm-empty-icon"><i class="bi bi-shield-slash" aria-hidden="true"></i></span>
                <p class="adm-empty-title">{{ $t('admin.acl.empty') }}</p>
            </div>

            <div v-else class="adm-table-wrap">
                <table class="adm-table">
                    <thead>
                        <tr>
                            <th scope="col">{{ $t('admin.acl.view') }}</th>
                            <th scope="col">{{ $t('admin.acl.status') }}</th>
                            <th scope="col">{{ $t('admin.acl.groupsallow') }}</th>
                            <th scope="col" class="is-end">{{ $t('admin.acl.actions') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="view in filteredViews" :key="view.id">
                            <td>
                                <div class="adm-identity">
                                    <span class="adm-avatar is-square" :style="{ '--adm-h': hueOf(view.name) }"
                                        aria-hidden="true"><i class="bi bi-grid-1x2-fill"></i></span>
                                    <div class="min-w-0">
                                        <span class="adm-identity-name">{{ view.name }}</span>
                                        <span class="adm-identity-meta">ID {{ view.id }}</span>
                                    </div>
                                </div>
                            </td>
                            <td>
                                <label class="adm-switch" :title="$t('admin.acl.toggleprotection')">
                                    <input type="checkbox" role="switch" :checked="view.protected"
                                        @change="ToggleProtection(view, $event)">
                                    <span class="adm-switch-track"></span>
                                    <span class="adm-switch-label">
                                        <i :class="view.protected ? 'bi bi-lock-fill' : 'bi bi-unlock'"
                                            aria-hidden="true"></i>
                                        {{ view.protected ? $t('admin.acl.protected') : $t('admin.acl.public') }}
                                    </span>
                                </label>
                            </td>
                            <td>
                                <div v-if="getAclGroupIds(view.id).length" class="adm-chips"
                                    :class="{ 'opacity-50': !view.protected }">
                                    <span v-for="gid in getAclGroupIds(view.id)" :key="gid" class="adm-chip"
                                        :style="{ '--adm-h': hueOf(getGroupName(gid)) }">
                                        {{ getGroupName(gid) }}
                                    </span>
                                </div>
                                <span v-else class="adm-none">{{ $t('admin.acl.nogroup') }}</span>
                            </td>
                            <td class="is-end">
                                <button type="button" class="adm-btn is-soft" @click="openAclModal(view)"
                                    data-bs-toggle="modal" data-bs-target="#ChangeGroups">
                                    <i class="bi bi-people-fill"></i>{{ $t('admin.acl.groups') }}
                                </button>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </AdminCard>
    </AdminPage>

    <!-- Groupes autorisés : chaque bascule est enregistrée aussitôt -->
    <div class="modal fade adm-modal" id="ChangeGroups" tabindex="-1" aria-labelledby="aclGroupsLabel"
        aria-hidden="true" :style="{ '--adm-c': section.color }">
        <div class="modal-dialog modal-dialog-centered">
            <div v-if="ViewAction" class="modal-content">
                <div class="modal-header">
                    <span class="adm-modal-icon"><i class="bi bi-people-fill" aria-hidden="true"></i></span>
                    <div class="flex-grow-1">
                        <h2 class="modal-title" id="aclGroupsLabel">{{ $t('admin.acl.groupsallow') }}</h2>
                        <p class="adm-modal-sub">{{ ViewAction.name }}</p>
                    </div>
                    <button type="button" class="btn-close" data-bs-dismiss="modal"
                        :aria-label="$t('global.close')"></button>
                </div>
                <div class="modal-body">
                    <p v-if="!ViewAction.protected" class="adm-note">
                        <i class="bi bi-unlock-fill" aria-hidden="true"></i>
                        <span>{{ $t('admin.acl.publicNote') }}</span>
                    </p>
                    <div v-if="groupsList.length" class="adm-toggles">
                        <button v-for="group in groupsList" :key="group.id" type="button" class="adm-toggle"
                            :class="{ 'is-active': isGroupAllowed(ViewAction.id, group.id) }"
                            :style="{ '--adm-h': hueOf(group.name) }"
                            :aria-pressed="isGroupAllowed(ViewAction.id, group.id)" @click="toggleGroup(group.id)">
                            <i :class="isGroupAllowed(ViewAction.id, group.id) ? 'bi bi-check-circle-fill' : 'bi bi-circle'"
                                aria-hidden="true"></i>
                            {{ group.name }}
                        </button>
                    </div>
                </div>
                <div class="modal-footer">
                    <button type="button" class="adm-btn is-primary" data-bs-dismiss="modal">
                        {{ $t('global.close') }}
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
