<script setup>
import { inject, watch } from 'vue';
import { useRouter } from 'vue-router';

const parameter = inject('parameters');
const router = useRouter();

// Les paramètres peuvent arriver après l'affichage (premier chargement) : on
// redirige dès que la vue par défaut est connue. replace, pour que « Précédent »
// ne ramène pas sur cette page qui redirigerait aussitôt.
watch(() => parameter.value.defaultview, (defaultview) => {
    if (defaultview) {
        router.replace(`/view/${defaultview}`);
    }
}, { immediate: true });
</script>

<template>
    <div class="row">
        <div class="col-md-12">
            <div class="card" aria-hidden="true" style="position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%);">
                <div class="card-header bg-primary">{{ $t('home.welcome') }}</div>
                <div class="card-body">
                    <h5 class="card-title placeholder-glow">
                        <span>{{ $t('home.header') }}</span>
                    </h5>
                    <p class="card-text">
                        {{ $t('home.message') }}
                    </p>
                </div>
            </div>
        </div>
    </div>
</template>
