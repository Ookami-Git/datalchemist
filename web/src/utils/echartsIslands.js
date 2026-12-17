import { parseChartConfig } from './echartsConfig.js';
import { resolveHeight } from './vueFlowSize.js';

/**
 * Îlots ECharts dans le HTML rendu par Nunjucks.
 *
 * Même principe que vueFlowIslands.js : le template ne laisse qu'un conteneur
 * et une configuration JSON, et la page monte le graphique dedans. C'est elle
 * qui porte le cycle de vie (thème, redimensionnement, libération), ce que le
 * JavaScript d'un objet ne peut pas faire proprement.
 *
 * Contrat côté template :
 *   <div data-echarts>{ "_dc": { "aspectRatio": "16/9" }, "series": [...] }</div>
 */

// Événements ECharts rediffusés en CustomEvent sur le conteneur.
const BRIDGED_EVENTS = ['click', 'dblclick', 'legendselectchanged', 'datazoom'];

// ECharts pèse lourd et la plupart des items n'en ont pas besoin : le chunk
// n'est chargé qu'au premier îlot rencontré, puis mémorisé.
let echartsPromise = null;

function loadEcharts() {
  if (!echartsPromise) {
    echartsPromise = import('echarts').catch((err) => {
      echartsPromise = null; // autorise une nouvelle tentative
      throw err;
    });
  }
  return echartsPromise;
}

function showError(el, message) {
  const box = document.createElement('div');
  box.className = 'text-danger';
  box.textContent = `ECharts: ${message}`;
  el.replaceChildren(box);
  el.setAttribute('data-echarts-mounted', 'true');
}

function bridge(el, name, detail) {
  el.dispatchEvent(new CustomEvent(`echarts:${name}`, { detail, bubbles: true }));
}

/**
 * Monte un graphique dans chaque `[data-echarts]` présent sous `root`.
 *
 * @param {HTMLElement|null} root – racine du HTML rendu (itemRoot)
 * @param {{ theme?: 'light'|'dark', resizeWidget?: (() => void)|null }} [options]
 * @returns {Promise<Array<{ el: HTMLElement, dispose: () => void }>>} îlots à démonter plus tard
 */
export async function mountEchartsIslands(root, { theme = 'light', resizeWidget = null } = {}) {
  if (!root) return [];

  const containers = root.querySelectorAll('[data-echarts]:not([data-echarts-mounted])');
  if (!containers.length) return [];

  let echarts;
  try {
    echarts = await loadEcharts();
  } catch (err) {
    console.error('Error loading ECharts:', err);
    containers.forEach((el) => showError(el, `failed to load (${err.message})`));
    return [];
  }

  const islands = [];

  containers.forEach((el) => {
    // Le navigateur a déjà décodé les entités HTML de l'autoescape Nunjucks en
    // parsant le innerHTML, donc `| dump` suffit côté template.
    const raw = el.dataset.echartsConfig ?? el.textContent ?? '';
    const { config, error } = parseChartConfig(raw);

    if (error) {
      showError(el, error);
      return;
    }

    const host = document.createElement('div');
    host.className = 'dc-echarts';
    host.style.width = '100%';
    host.style.height = `${Math.round(resolveHeight(config.sizing, { width: el.clientWidth }))}px`;
    el.replaceChildren(host);
    el.setAttribute('data-echarts-mounted', 'true');

    let chart;
    try {
      chart = echarts.init(host, theme === 'dark' ? 'dark' : null, { renderer: config.renderer });
      chart.setOption(config.option);
    } catch (err) {
      console.error('Error mounting ECharts island:', err);
      chart?.dispose();
      showError(el, `mount failed (${err.message})`);
      return;
    }

    BRIDGED_EVENTS.forEach((name) => {
      chart.on(name, (params) => bridge(el, name, { params, chart }));
    });

    // --- Dimensionnement : suit la largeur du conteneur (widget redimensionné,
    // fenêtre, menu replié...). La hauteur n'en dépend qu'en mode `aspect`.
    let frame = null;
    let appliedHeight = null;

    const applySize = () => {
      frame = null;
      if (chart.isDisposed()) return;

      const next = Math.round(resolveHeight(config.sizing, { width: el.clientWidth }));
      // Seuil du pixel : coupe la boucle observer -> hauteur -> observer.
      const heightChanged = appliedHeight === null || Math.abs(next - appliedHeight) >= 1;
      if (heightChanged) {
        appliedHeight = next;
        host.style.height = `${next}px`;
      }

      chart.resize();
      if (heightChanged && resizeWidget) resizeWidget();
    };

    const scheduleApplySize = () => {
      if (frame !== null) return;
      frame = requestAnimationFrame(applySize);
    };

    let observer = null;
    if (typeof ResizeObserver === 'function') {
      observer = new ResizeObserver(scheduleApplySize);
      observer.observe(el);
    }
    applySize();

    islands.push({
      el,
      dispose() {
        observer?.disconnect();
        observer = null;
        if (frame !== null) {
          cancelAnimationFrame(frame);
          frame = null;
        }
        if (!chart.isDisposed()) chart.dispose();
      },
    });

    // Le JavaScript de l'objet s'exécute avant le montage : il peut donc poser
    // son écouteur et recevoir l'instance ici, pour ce que le JSON ne sait pas
    // exprimer (formatters en fonction, mises à jour dynamiques...).
    bridge(el, 'ready', { chart, echarts });
  });

  return islands;
}

/**
 * Libère les graphiques et vide le tableau passé en argument.
 *
 * @param {Array<{ el: HTMLElement, dispose: () => void }>} islands
 */
export function unmountEchartsIslands(islands) {
  if (!Array.isArray(islands)) return;

  islands.forEach(({ el, dispose }) => {
    try {
      dispose();
    } catch {
      // Ignore teardown race conditions during route transitions.
    }
    el?.removeAttribute('data-echarts-mounted');
  });

  islands.length = 0;
}
