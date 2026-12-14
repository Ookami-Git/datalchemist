<script setup>
import ApiTokens from '@/components/ApiTokens.vue';
</script>

<template>
    <!-- Reprend la mise en page partagée des pages d'administration (ACL). -->
    <section class="admin-acl-page container-fluid px-0 py-1 py-lg-2">
        <div class="d-flex flex-column gap-3 gap-xxl-4">
            <header class="card admin-acl-hero shadow-sm">
                <div class="card-body d-flex flex-column flex-lg-row align-items-lg-center gap-3">
                    <div class="admin-acl-hero-icon">
                        <i class="bi bi-key-fill"></i>
                    </div>
                    <div class="flex-grow-1">
                        <p class="admin-acl-kicker mb-1">{{ $t('admin.header') }}</p>
                        <h4 class="mb-1">{{ $t('apitokens.header') }}</h4>
                        <p class="mb-0 text-secondary">{{ $t('apitokens.adminSubtitle') }}</p>
                    </div>
                </div>
            </header>

            <article class="card admin-acl-panel shadow-sm">
                <div class="card-body p-3 p-lg-4">
                    <ApiTokens mode="admin" />
                </div>
            </article>
        </div>
    </section>
</template>
