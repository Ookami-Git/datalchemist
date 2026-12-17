<script setup>
import { computed, inject } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import global from './global.vue'
import acl from './acl.vue'
import users from './users.vue'
import groups from './groups.vue'
import navbar from './navbar.vue'
import connectors from './connectors.vue'
import apitokens from './apitokens.vue'
import { SECTIONS, SECTION_GROUPS } from './ui/sections.js'

const parameters = inject('parameters');
const save = inject('save');
const skipNextRouteTransition = inject('skipNextRouteTransition', null);
const route = useRoute();
const router = useRouter();

const goNoTransition = () => {
    if (skipNextRouteTransition) {
        skipNextRouteTransition();
    }
};

const tabs = {
    global,
    acl,
    users,
    groups,
    navbar,
    connectors,
    apitokens
}

const activeTab = computed(() => tabs[route.params.page] || global);

const releaseVersion = computed(() => parameters?.value?.release?.version || 'dev');
const releaseDate = computed(() => {
    const rawDate = parameters?.value?.release?.date;
    if (!rawDate) {
        return 'unknown';
    }
    return rawDate.split('T')[0];
});

const hasUnsavedChanges = () => Boolean(save?.value?.show && !save?.value?.disabled);

const isAdminPageSwitch = (to, from) =>
    to?.name === 'admin' &&
    from?.name === 'admin' &&
    to?.params?.page !== from?.params?.page;

const canLeaveAdminTab = async (to, from) => {
    if (!isAdminPageSwitch(to, from) || !hasUnsavedChanges()) {
        return true;
    }

    if (!save?.value?.confirmLeave) {
        return true;
    }

    return await save.value.confirmLeave();
};

async function handleAdminTabClick(event, page, navigate) {
    // Let RouterLink/browser handle middle-click and modifier-key navigation.
    if (event.button !== 0 || event.metaKey || event.altKey || event.ctrlKey || event.shiftKey) {
        return;
    }

    if (route.params.page === page) {
        event.preventDefault();
        // Déjà sur cet onglet : s'il affiche un sous-écran (?connector=…), le
        // lien ramène à sa racine.
        if (Object.keys(route.query).length > 0) {
            goNoTransition();
            router.push({ name: 'admin', params: { page } });
        }
        return;
    }

    const targetRoute = { name: 'admin', params: { page } };
    if (!(await canLeaveAdminTab(targetRoute, route))) {
        event.preventDefault();
        return;
    }

    goNoTransition();
    navigate(event);
}
</script>

<template>
    <section class="adm">
        <aside class="adm-nav">
            <div class="adm-nav-head">
                <span class="adm-nav-head-icon"><i class="bi bi-gear-fill" aria-hidden="true"></i></span>
                <div class="min-w-0">
                    <span class="adm-nav-title">{{ $t('admin.header') }}</span>
                    <span class="adm-nav-sub">{{ parameters?.name }}</span>
                </div>
            </div>

            <nav class="adm-nav-scroll" :aria-label="$t('admin.header')">
                <div v-for="group in SECTION_GROUPS" :key="group.labelKey" class="adm-nav-group">
                    <p class="adm-nav-label">{{ $t(group.labelKey) }}</p>
                    <RouterLink v-for="page in group.pages" :key="page" :to="{ name: 'admin', params: { page } }"
                        custom v-slot="{ href, navigate, isActive }">
                        <a :href="href" class="adm-nav-link" :class="{ 'is-active': isActive }"
                            :style="{ '--adm-c': SECTIONS[page].color }"
                            :aria-current="isActive ? 'page' : undefined"
                            @click="handleAdminTabClick($event, page, navigate)">
                            <span class="adm-nav-icon"><i :class="SECTIONS[page].icon" aria-hidden="true"></i></span>
                            <span>{{ $t(SECTIONS[page].labelKey) }}</span>
                        </a>
                    </RouterLink>
                </div>
            </nav>

            <div class="adm-nav-foot">
                <img src="/logo.png" alt="">
                <div class="adm-nav-product">
                    <strong>Datalchemist</strong>
                    <span>{{ releaseVersion }} · {{ releaseDate }}</span>
                </div>
                <a :href="'https://github.com/Ookami-Git/datalchemist/releases/tag/' + releaseVersion"
                    class="adm-nav-ext" target="_blank" rel="noopener" title="Changelog" aria-label="Changelog">
                    <i class="bi bi-journal-text"></i>
                </a>
                <a href="https://github.com/Ookami-Git/datalchemist/" class="adm-nav-ext" target="_blank"
                    rel="noopener" title="GitHub" aria-label="GitHub">
                    <i class="bi bi-github"></i>
                </a>
            </div>
        </aside>

        <main class="adm-content">
            <component :is="activeTab" />
        </main>
    </section>
</template>
