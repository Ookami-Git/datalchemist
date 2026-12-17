// Paramètres d'une source de type URL : structure complète et nettoyage des
// en-têtes avant enregistrement.

// Noms proposés à la saisie d'un en-tête HTTP.
export const COMMON_HEADERS = [
  'Accept',
  'Accept-Language',
  'Authorization',
  'Cache-Control',
  'Content-Type',
  'Cookie',
  'User-Agent',
  'X-API-Key',
];

const defaultUrlParameters = () => ({
  method: 'GET',
  headers: [],
  data: '',
  authentication: {
    enabled: false,
    user: '',
    password: '',
  },
  skipverify: false,
  proxy: '',
});

const defaultAwsAuthParameters = () => ({
  enabled: false,
  access_key: '',
  secret_key: '',
  region: '',
  service: '',
});

const isPlainObject = (value) => Boolean(value) && typeof value === 'object' && !Array.isArray(value);

/**
 * Complète les paramètres URL avec les valeurs par défaut manquantes, sans
 * toucher à celles déjà présentes.
 */
export function normalizeUrlParameters(value) {
  const url = { ...defaultUrlParameters(), ...(isPlainObject(value) ? value : {}) };

  url.headers = Array.isArray(url.headers)
    ? url.headers.filter(isPlainObject).map((header) => ({
      ...header,
      key: String(header.key ?? ''),
      value: String(header.value ?? ''),
    }))
    : [];

  url.aws_auth = { ...defaultAwsAuthParameters(), ...(isPlainObject(url.aws_auth) ? url.aws_auth : {}) };

  return url;
}

/** Retire les lignes d'en-tête sans nom (lignes ajoutées puis laissées vides). */
export function cleanHeaders(headers) {
  if (!Array.isArray(headers)) return [];
  return headers
    .filter((header) => isPlainObject(header) && String(header.key ?? '').trim() !== '')
    .map((header) => ({ ...header, key: String(header.key).trim() }));
}
