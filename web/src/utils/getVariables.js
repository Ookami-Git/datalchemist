const GET_VARIABLE_REGEX = /get\.([A-Za-z_$][A-Za-z0-9_$]*)|get\[['"]([^'"\]]+)['"]\]/g;

export function extractGetVariableNames(value) {
  const input = typeof value === 'string' ? value : JSON.stringify(value ?? {});
  const names = new Set();
  let match;

  while ((match = GET_VARIABLE_REGEX.exec(input)) !== null) {
    names.add(match[1] || match[2]);
  }

  return Array.from(names).sort((a, b) => a.localeCompare(b));
}

export function parseGetQuery(input) {
  const raw = `${input || ''}`.trim();
  if (!raw) return {};

  const normalized = raw.startsWith('?') ? raw.slice(1) : raw;
  const searchParams = new URLSearchParams(normalized);
  const parsed = {};

  for (const [key, value] of searchParams.entries()) {
    if (!key) continue;

    if (Object.prototype.hasOwnProperty.call(parsed, key)) {
      const current = parsed[key];
      parsed[key] = Array.isArray(current) ? [...current, value] : [current, value];
    } else {
      parsed[key] = value;
    }
  }

  return parsed;
}

export function formatGetQuery(params = {}) {
  const searchParams = new URLSearchParams();

  Object.entries(params || {}).forEach(([key, value]) => {
    if (!key) return;

    if (Array.isArray(value)) {
      value.forEach((entry) => searchParams.append(key, entry ?? ''));
    } else {
      searchParams.append(key, value ?? '');
    }
  });

  return searchParams.toString();
}

export function valuesForGetVariables(names, savedValues = {}, defaultValues = {}) {
  const values = {};

  names.forEach((name) => {
    values[name] = savedValues?.[name] ?? defaultValues?.[name] ?? '';
  });

  return values;
}

export function mergeGetVariableDefaults(names, params = {}, fallbackValue = '') {
  const merged = { ...(params || {}) };

  names.forEach((name) => {
    if (!Object.prototype.hasOwnProperty.call(merged, name)) {
      merged[name] = fallbackValue;
    }
  });

  return merged;
}

export function effectiveGetQuery(previewQuery = {}, routeQuery = {}) {
  const hasPreviewQuery = Object.keys(previewQuery || {}).length > 0;
  return hasPreviewQuery ? previewQuery : (routeQuery || {});
}

// Règles de contrôle des variables GET d'une source (`getRules`), appliquées
// par le serveur avant le rendu de la source.

export const GET_RULE_TYPES = ['string', 'int', 'number', 'bool', 'enum'];

// Contraintes qui ont un sens pour chaque type : les autres sont écartées, pour
// qu'un changement de type ne laisse pas une contrainte orpheline.
const GET_RULE_CONSTRAINTS = {
  string: ['minLength', 'maxLength', 'pattern'],
  int: ['min', 'max'],
  number: ['min', 'max'],
  bool: [],
  enum: ['values']
};

function toNumber(value) {
  if (value === '' || value === null || value === undefined) return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function toValues(value) {
  const list = Array.isArray(value) ? value : `${value ?? ''}`.split(',');
  return [...new Set(list.map((entry) => `${entry ?? ''}`.trim()).filter(Boolean))];
}

// Ramène une règle à sa forme enregistrée, ou null si elle ne contrôle rien
// (pas de type choisi).
export function normalizeGetRule(rule) {
  if (!rule || typeof rule !== 'object' || !GET_RULE_TYPES.includes(rule.type)) {
    return null;
  }

  const normalized = { type: rule.type };
  if (rule.required === true) normalized.required = true;

  GET_RULE_CONSTRAINTS[rule.type].forEach((field) => {
    if (field === 'pattern') {
      if (typeof rule.pattern === 'string' && rule.pattern !== '') normalized.pattern = rule.pattern;
    } else if (field === 'values') {
      normalized.values = toValues(rule.values);
    } else {
      let number = toNumber(rule[field]);
      if (number !== null && (field === 'minLength' || field === 'maxLength')) {
        number = Math.max(0, Math.trunc(number));
      }
      if (number !== null && rule.type === 'int') number = Math.trunc(number);
      if (number !== null) normalized[field] = number;
    }
  });

  return normalized;
}

export function normalizeGetRules(rules) {
  const normalized = {};
  if (!rules || typeof rules !== 'object' || Array.isArray(rules)) return normalized;

  Object.keys(rules).sort((a, b) => a.localeCompare(b)).forEach((name) => {
    const rule = normalizeGetRule(rules[name]);
    if (name && rule) normalized[name] = rule;
  });

  return normalized;
}

// Retourne les règles avec celle de `name` remplacée, ou retirée si elle ne
// contrôle plus rien.
export function withGetRule(rules, name, rule) {
  return normalizeGetRules({ ...(rules || {}), [name]: rule });
}

// Variables à présenter dans l'éditeur : celles que la source utilise, plus
// celles qui ont encore une règle sans être utilisées — une règle invisible
// (obligatoire, par exemple) ferait échouer la source sans explication.
export function getRuleVariableNames(detectedNames = [], rules = {}) {
  const names = new Set([...(detectedNames || []), ...Object.keys(normalizeGetRules(rules))]);
  return Array.from(names).sort((a, b) => a.localeCompare(b));
}
