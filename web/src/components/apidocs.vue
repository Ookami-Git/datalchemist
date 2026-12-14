<script setup>
import { inject, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import axios from 'axios';
import YAML from 'yaml';
import { useActiveTheme } from '@/utils/useActiveTheme.js';

const apiUrl = inject('apiUrl');
const parameters = inject('parameters');

// Le thème sombre de Swagger UI s'active par la classe dark-mode sur <html> :
// on la suit sur le thème de l'application, et on la retire en quittant la
// page pour ne rien laisser derrière soi.
const { activeTheme } = useActiveTheme(parameters);
const applyTheme = (theme) => document.documentElement.classList.toggle('dark-mode', theme === 'dark');
watch(activeTheme, applyTheme, { immediate: true });
onBeforeUnmount(() => document.documentElement.classList.remove('dark-mode'));

const container = ref(null);
const isLoading = ref(true);
const loadError = ref('');
const specUrl = `${apiUrl}/openapi.yaml`;

onMounted(async () => {
    try {
        // Swagger UI n'est téléchargé qu'en ouvrant cette page : il pèse plus
        // lourd que le reste de l'interface réunie.
        const [{ default: SwaggerUIBundle }, response] = await Promise.all([
            import('swagger-ui-dist/swagger-ui-bundle.js'),
            axios.get(specUrl, { responseType: 'text' }),
            import('swagger-ui-dist/swagger-ui.css'),
        ]);

        const spec = YAML.parse(response.data);
        // La spec déclare un serveur relatif ; ici on vise exactement l'adresse
        // de l'application, y compris quand elle est servie sous un sous-chemin.
        spec.servers = [{ url: apiUrl.replace(/\/?api$/, '') || window.location.origin }];

        SwaggerUIBundle({
            spec,
            domNode: container.value,
            deepLinking: false,
            docExpansion: 'none',
            filter: true,
            // Même origine : le cookie de session part avec « Try it out », un
            // jeton API peut aussi être saisi via « Authorize ».
            withCredentials: true,
            persistAuthorization: false,
            displayRequestDuration: true,
        });
    } catch (error) {
        loadError.value = error?.response?.data?.error || error.message;
    } finally {
        isLoading.value = false;
    }
});
</script>

<template>
    <section class="container-fluid py-2 py-lg-3 apidocs-page">
        <header class="card apidocs-hero border-0 shadow-sm mb-3">
            <div class="card-body d-flex flex-column flex-md-row align-items-md-center gap-3">
                <div class="apidocs-hero-icon" aria-hidden="true">
                    <i class="bi bi-braces"></i>
                </div>
                <div class="flex-grow-1">
                    <p class="apidocs-kicker mb-1">API REST · OpenAPI 3.1</p>
                    <h4 class="mb-1">{{ $t('apidocs.title') }}</h4>
                    <p class="mb-0 text-secondary">{{ $t('apidocs.subtitle') }}</p>
                </div>
                <div class="d-flex flex-wrap gap-2 flex-shrink-0">
                    <RouterLink :to="{ name: 'profil' }" class="btn btn-outline-secondary apidocs-btn">
                        <i class="bi bi-key me-1"></i>{{ $t('apitokens.header') }}
                    </RouterLink>
                    <a :href="specUrl" target="_blank" rel="noopener" class="btn btn-primary apidocs-btn">
                        <i class="bi bi-filetype-yml me-1"></i>openapi.yaml
                    </a>
                </div>
            </div>
        </header>

        <div v-if="loadError" class="alert alert-danger" role="alert">
            {{ $t('apidocs.error') }} : {{ loadError }}
        </div>
        <div v-if="isLoading" class="text-center py-5">
            <span class="spinner-border" role="status" aria-hidden="true"></span>
        </div>

        <div v-show="!isLoading && !loadError" class="card shadow-sm apidocs-card">
            <div ref="container"></div>
        </div>
    </section>
</template>

<style scoped>
.apidocs-page {
    max-width: 1400px;
}

.apidocs-hero {
    position: relative;
    overflow: hidden;
    border: 1px solid var(--bs-border-color-translucent) !important;
    border-radius: 1rem;
    background: linear-gradient(120deg, var(--bs-primary-bg-subtle) 0%, var(--bs-body-bg) 55%);
}

.apidocs-hero::after {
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

.apidocs-hero-icon {
    width: 3.2rem;
    height: 3.2rem;
    border-radius: 0.85rem;
    display: grid;
    place-items: center;
    flex-shrink: 0;
    color: #fff;
    font-size: 1.3rem;
    background: linear-gradient(145deg, rgba(var(--bs-primary-rgb), 0.95), rgba(var(--bs-primary-rgb), 0.7));
    box-shadow: 0 0.55rem 1.4rem rgba(var(--bs-primary-rgb), 0.28);
}

.apidocs-kicker {
    font-size: 0.72rem;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--bs-secondary-color);
}

.apidocs-btn {
    position: relative;
    z-index: 1;
    border-radius: 0.75rem;
}

.apidocs-card {
    border: 1px solid var(--bs-border-color-translucent);
    border-radius: 1rem;
    overflow: hidden;
}

/* Fonds repris du thème Swagger UI, pour que la carte ne tranche pas. */
.apidocs-card {
    background: #fff;
}

:global(html.dark-mode) .apidocs-card {
    background: #1c2022;
}
</style>
