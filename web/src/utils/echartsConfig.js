import { normalizeSizing } from './vueFlowSize.js';

/**
 * Parsing et normalisation de la configuration d'un îlot ECharts.
 *
 * Le contenu de l'îlot est l'objet `option` d'ECharts tel quel : aucune clé
 * n'est traduite, ce qui suit l'évolution de la lib sans mapping à maintenir.
 * Seule la clé `_dc` est réservée à l'îlot (dimensionnement, moteur de rendu)
 * et retirée avant `setOption`.
 *
 * Module volontairement pur (aucun import Vue/DOM) pour être testable avec
 * `node --test`, cf. echartsIslands.js pour le montage.
 */

export const ISLAND_KEY = '_dc';

export const RENDERERS = ['canvas', 'svg'];
export const DEFAULT_RENDERER = 'canvas';

/**
 * @param {string|object} raw – JSON brut (textContent du conteneur) ou objet déjà parsé
 * @returns {{ config: { option: object, sizing: object, renderer: string }, error?: undefined }
 *          | { error: string, config?: undefined }}
 */
export function parseChartConfig(raw) {
  let parsed = raw;

  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    if (!trimmed) return { error: 'empty configuration' };
    try {
      parsed = JSON.parse(trimmed);
    } catch (err) {
      return { error: `invalid JSON (${err.message})` };
    }
  }

  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return { error: 'configuration must be a JSON object' };
  }

  const { [ISLAND_KEY]: island, ...option } = parsed;

  if (island !== undefined && (island === null || typeof island !== 'object' || Array.isArray(island))) {
    return { error: `"${ISLAND_KEY}" must be a JSON object` };
  }

  const settings = island ?? {};

  // Les thèmes ECharts posent un fond opaque, qui jure avec celui de la carte.
  if (option.backgroundColor === undefined) option.backgroundColor = 'transparent';

  const renderer = typeof settings.renderer === 'string'
    && RENDERERS.includes(settings.renderer.trim().toLowerCase())
    ? settings.renderer.trim().toLowerCase()
    : DEFAULT_RENDERER;

  const sizing = normalizeSizing(settings);
  // `height: "fill"` n'est pas géré ici : repli sur la hauteur fixe par défaut.
  if (sizing.mode === 'fill') sizing.mode = 'fixed';

  return { config: { option, sizing, renderer } };
}
