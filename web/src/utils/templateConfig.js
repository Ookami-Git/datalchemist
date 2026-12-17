// Configuration d'un template visuel : reprise lors d'un changement de
// template et comparaison avec les valeurs par défaut.

/**
 * Configuration de départ d'un nouveau template, en reprenant de l'ancien les
 * réglages qui existent des deux côtés (même clé, même type de champ).
 */
export function carryTemplateConfig(previousTemplate, previousConfig, nextTemplate) {
  const config = { ...(nextTemplate?.defaults || {}) };
  if (!previousTemplate || !nextTemplate || !previousConfig) return config;

  const previousTypes = new Map((previousTemplate.fields || []).map((field) => [field.key, field.type]));
  (nextTemplate.fields || []).forEach((field) => {
    if (previousTypes.get(field.key) !== field.type) return;
    if (previousConfig[field.key] === undefined) return;
    config[field.key] = previousConfig[field.key];
  });

  return config;
}

/** Vrai si la configuration s'écarte des valeurs par défaut du template. */
export function isTemplateConfigCustomized(template, config) {
  if (!template) return false;
  const defaults = template.defaults || {};
  // Un réglage absent vaut sa valeur par défaut.
  return Object.keys(config || {})
    .some((key) => JSON.stringify(config[key]) !== JSON.stringify(defaults[key]));
}
