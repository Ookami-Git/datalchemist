<script setup>
import { inject, watch, onMounted, nextTick, provide } from 'vue';
import { useRoute } from 'vue-router';;
import { GridStack } from 'gridstack';
import 'gridstack/dist/gridstack.min.css';
import placeHolder from './items/ItemPlaceHolder.vue';
import Item from './items/item.vue';

const route = useRoute();

// Declare reactive variables
const props = defineProps({
    structure: {
        type: Object,
        required: true
    },
    viewItems: {
        type: Object,
        default: null
    }
});
// Données figées d'un objet, ou null tant que ses sources ne sont pas chargées.
const itemData = inject('itemData', () => null);

let grid = null;

function getGridItems(structure) {
    if (structure && typeof structure === 'object' && 'items' in structure) {
        const items = structure.items;
        if (Array.isArray(items) && items.length > 0 && 'x' in items[0]) {
            return items;
        }
    }
}

// Fonction utilitaire pour ajuster la taille de chaque widget à son contenu (GridStack sizeToContent)
function resizeWidget() {
    nextTick(() => {
        if (!grid || !grid.engine || !grid.engine.nodes) return;
        grid.engine.nodes.forEach(node => {
            if (node.el && node.el.classList.contains('auto-resize-enabled')) {
                if (typeof grid.resizeToContent === 'function') {
                    grid.resizeToContent(node.el);
                }
            }
        });
    });
}

provide('resizeWidget', resizeWidget);

watch(route, async () => {
    nextTick(() => {
        if (grid) grid.destroy(false);
        nextTick(initGridStack);
    });
}, { immediate: true });

function initGridStack() {
    if (props.structure.version === 2) {
        grid = GridStack.init({
            float: (props.structure && props.structure.float) || false,
            cellHeight: '70px',
            column: 12,
            margin: 10,
            disableOneColumnMode: false,
            disableDrag: true,
            disableResize: true,
        }, '.grid-stack');
    }
}

onMounted(() => {
    nextTick(() => {
        if (props.structure) initGridStack();
    });
});
</script>

<template>
    <div class="grid-stack">
        <div v-for="item in getGridItems(props.structure)" :key="item.id" class="grid-stack-item"
            :class="item.autoResize ? 'auto-resize-enabled' : 'auto-resize-disabled'" :gs-x="item.x" :gs-y="item.y"
            :gs-w="item.w" :gs-h="item.h" :gs-id="item.id" :id="item.id">
            <div class="grid-stack-item-content card">
                <!-- GridStack.resizeToContent() ne mesure que le premier enfant du contenu :
                     en-tête et corps partagent donc une enveloppe, sinon un widget titré
                     en autoResize prend la hauteur de son seul en-tête. -->
                <div class="widget-card-inner">
                    <div v-if="item.title" class="card-header widget-card-header" v-html="item.title"></div>
                    <div class="card-body">
                        <Item v-if="itemData(item.itemid)" :data="itemData(item.itemid)"
                            :itemDescribe="props.viewItems[`i${item.itemid}`]" />
                        <div v-else>
                            <placeHolder />
                        </div>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>

<style scoped>
/* Gridstack custom spacing */
.grid-stack {
    margin-top: 10px;
}

/* Enveloppe en-tête + corps : reprend la colonne flex de la carte. */
.widget-card-inner {
    display: flex;
    flex-direction: column;
}

/* Taille fixe : l'enveloppe remplit la carte, le corps défile à l'intérieur. */
.auto-resize-disabled .widget-card-inner {
    flex: 1 1 auto;
    min-height: 0;
}

/* autoResize : hauteur naturelle, c'est elle que GridStack mesure. */
.auto-resize-enabled .widget-card-inner {
    flex: 0 0 auto;
}
</style>