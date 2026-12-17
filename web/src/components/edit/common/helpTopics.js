// Contenu de l'aide-mémoire des éditeurs, en données : chaque rubrique liste
// des entrées (un extrait de code, son explication, d'éventuels exemples).
//
// - `contexts` : écrans où l'entrée ou la rubrique a un sens ('item', 'source').
// - `kinds`    : fichiers concernés ('html', 'js') ; sert à remonter les
//                rubriques utiles selon l'onglet ouvert.
// - `insert`   : texte inséré au curseur (par défaut `code`).
// - `examples` : exemples « entrée => résultat », affichés mais non insérés.

const today = new Date().toISOString().slice(0, 10);

const variables = [
  { name: 'sid', code: '{{ sid.s1.foo }}', descKey: 'templateVariables.sid', scopeKey: 'templateVariables.scope.items_sources', contexts: ['item', 'source'] },
  { name: 'sn', code: '{{ sn.mySource.foo }}', descKey: 'templateVariables.sn', scopeKey: 'templateVariables.scope.items_sources', contexts: ['item', 'source'] },
  { name: 'get', code: '{{ get.foo[0] }}', descKey: 'templateVariables.get', scopeKey: 'templateVariables.scope.items_sources', contexts: ['item', 'source'] },
  { name: 'var.global', code: '{{ var.global.varname }}', descKey: 'templateVariables.var', scopeKey: 'templateVariables.scope.template_variables', contexts: ['item'] },
  { name: 'var.loop', code: '{{ var.loop.varname }}', descKey: 'templateVariables.var_loop', scopeKey: 'templateVariables.scope.object_loop', contexts: ['item'] },
  { name: 'secret', code: '{{ secret.my_secret | secret }}', descKey: 'templateVariables.secret', scopeKey: 'templateVariables.scope.sources_only', contexts: ['source'] },
  { name: 'param', code: '{{ get.foo[0] | param }}', descKey: 'templateVariables.param', scopeKey: 'templateVariables.scope.source_query', contexts: ['source'] },
  { name: 'item', code: '{{ item.foo }}', descKey: 'templateVariables.source_item', scopeKey: 'templateVariables.scope.source_loop', contexts: ['source'] },
  { name: 'value', code: '{{ value }}', descKey: 'templateVariables.value', scopeKey: 'templateVariables.scope.object_loop', contexts: ['item'] },
  { name: 'key', code: '{{ key }}', descKey: 'templateVariables.key', scopeKey: 'templateVariables.scope.object_loop', contexts: ['item'] },
  { name: 'item', code: '{{ item.foo }}', descKey: 'templateVariables.object_item', scopeKey: 'templateVariables.scope.object_loop', contexts: ['item'] },
].map((entry) => ({ ...entry, lang: 'nunjucks' }));

export const helpTopics = [
  {
    key: 'variables',
    titleKey: 'templateVariables.title',
    icon: 'bi bi-braces',
    kinds: ['html', 'js'],
    contexts: ['item', 'source'],
    noteKey: 'templateVariables.note',
    entries: variables,
  },
  {
    key: 'nunjucks',
    title: 'Nunjucks',
    icon: 'bi bi-code-slash',
    kinds: ['html', 'js'],
    contexts: ['item'],
    descKey: 'edititem.nunjucks.description',
    link: 'https://mozilla.github.io/nunjucks/templating.html',
    groupKey: 'edititem.nunjucks.customfilter',
    entries: [
      {
        name: 'date',
        descKey: 'edititem.nunjucks.date.description',
        lang: 'nunjucks',
        code: "{{ var_date | date('outputformat','inputformat') }}",
        link: 'https://momentjs.com/docs/#/displaying/format/',
        linkLabel: 'MomentJS format',
        examples: [
          '{{ "2022-01-10" | date("DD MMM YYYY") }}\n=> 10 jan 2022',
          `{{ now | date('YYYY-MM-DD') }}\n=> ${today} ("now" is undefined var, result is today)`,
          `{{ "01/12/2022" | date('YYYY-MM-DD','DD/MM/YYYY') }}\n=> 2022-12-01`,
        ],
      },
      {
        name: 'find',
        descKey: 'edititem.nunjucks.find.description',
        lang: 'nunjucks',
        code: "{{ var_array | find('key.path', 'value') }}",
      },
      {
        name: 'fromjson',
        descKey: 'edititem.nunjucks.fromjson.description',
        lang: 'nunjucks',
        code: '{{ var_jsonstring | fromjson }}',
      },
      {
        name: 'setAttribute',
        descKey: 'edititem.nunjucks.setattribute.description',
        lang: 'nunjucks',
        code: "{{ var_object | setAttribute('key.path', 'value') }}",
        examples: [
          `{{ {"key1": "value1"} | setAttribute('key2', 'new key/value') }}\n=> {"key1": "value1", "key2": "new value"}`,
          `{{ {"key.with.dot": "value1", "key2": "value2"} | setAttribute('key\\\\.with\\\\.dot', 'new value') }}\n=> {"key.with.dot": "new value", "key2": "value2"}`,
          `{{ { "key1": {"level1":"value1"} } | setAttribute('key1.level1', {"level2":"new value"}) }}\n=> {"key1":{"level1":{"level2":"new value"}}}`,
        ],
      },
      {
        name: 'split',
        descKey: 'edititem.nunjucks.split.description',
        lang: 'nunjucks',
        code: "{{ var_string | split('separator') }}",
        examples: [
          `{{ "a,b,c" | split(',') }}\n=> ["a", "b", "c"]`,
          `{{ "one two three" | split(' ') }}\n=> ["one", "two", "three"]`,
        ],
      },
    ],
  },
  {
    key: 'icons',
    titleKey: 'edititem.icons.header',
    icon: 'bi bi-emoji-smile',
    kinds: ['html'],
    contexts: ['item'],
    descKey: 'edititem.icons.description',
    entries: [
      { name: 'Bootstrap Icons', lang: 'html', code: '<i class="bi bi-[icon-name]"></i>', link: 'https://icons.getbootstrap.com/', linkLabel: 'icons.getbootstrap.com' },
      { name: 'Font Awesome', lang: 'html', code: '<i class="fa fa-[icon-name]"></i>', link: 'https://fontawesome.com/search?o=r&m=free', linkLabel: 'fontawesome.com' },
    ],
  },
  {
    key: 'datatables',
    title: 'DataTables',
    icon: 'bi bi-table',
    kinds: ['html', 'js'],
    contexts: ['item'],
    descKey: 'edititem.datatable.description',
    link: 'https://datatables.net/examples/index',
    entries: [
      { name: 'HTML', kind: 'html', lang: 'html', code: '<table id="uniquetableid" class="table datatable">...</table>' },
      { name: 'JavaScript', kind: 'js', lang: 'javascript', code: "new DataTable('#uniquetableid', { dom: 'Bfrtip', buttons: ['copy' , 'csv', 'excel'] });" },
    ],
  },
  {
    key: 'mermaid',
    title: 'Mermaid',
    icon: 'bi bi-diagram-2',
    kinds: ['html'],
    contexts: ['item'],
    descKey: 'edititem.mermaid.description',
    link: 'https://mermaid.js.org/intro/',
    entries: [
      { lang: 'html', code: '<pre class="mermaid"></pre>' },
    ],
  },
  {
    key: 'vueflow',
    title: 'Vue Flow',
    icon: 'bi bi-diagram-3',
    kinds: ['html', 'js'],
    contexts: ['item'],
    descKey: 'edititem.vueflow.description',
    link: 'https://vueflow.dev/guide/',
    entries: [
      {
        titleKey: 'edititem.global.syntax',
        lang: 'html',
        code: `<div data-vueflow>
{
  "nodes": [...],
  "edges": [...]
}
</div>`,
      },
      {
        descKey: 'edititem.vueflow.dump',
        lang: 'nunjucks',
        code: '<div data-vueflow>{{ var_flow | dump }}</div>',
      },
      {
        titleKey: 'edititem.global.examples',
        lang: 'html',
        code: `<div data-vueflow>
{
  "aspectRatio": "16/9",
  "fitViewOnInit": true,
  "nodes": [
    { "id": "1", "type": "input", "position": {"x": 0, "y": 0}, "label": "Source" },
    { "id": "2", "position": {"x": 220, "y": 0}, "label": "Transform" },
    { "id": "3", "type": "output", "position": {"x": 440, "y": 0}, "label": "View" }
  ],
  "edges": [
    { "id": "e1-2", "source": "1", "target": "2", "type": "smoothstep", "animated": true },
    { "id": "e2-3", "source": "2", "target": "3", "markerEnd": "arrowclosed" }
  ]
}
</div>`,
      },
      { groupKey: 'edititem.vueflow.sizing', groupDescKey: 'edititem.vueflow.sizing_description', name: 'aspectRatio', descKey: 'edititem.vueflow.sizing_aspect', lang: 'json', code: '{ "aspectRatio": "16/9", "maxHeight": "600px" }' },
      { name: 'height', descKey: 'edititem.vueflow.sizing_fixed', lang: 'json', code: '{ "height": "420px" }' },
      { name: 'height: "fill"', descKey: 'edititem.vueflow.sizing_fill', lang: 'json', code: '{ "height": "fill", "minHeight": "200px" }' },
      {
        groupKey: 'edititem.vueflow.options',
        groupDescKey: 'edititem.vueflow.options_description',
        name: 'nodes',
        lang: 'json',
        code: `{
  "id": "1",
  "position": { "x": 0, "y": 0 },
  "label": "Server",
  "type": "input",
  "class": "bg-success text-white",
  "sourcePosition": "right",
  "draggable": false,
  "data": { "anything": "available in custom nodes" }
}`,
      },
      {
        name: 'edges',
        lang: 'json',
        code: `{
  "id": "e1-2",
  "source": "1",
  "target": "2",
  "type": "smoothstep",
  "label": "42 rows",
  "animated": true,
  "markerEnd": "arrowclosed",
  "style": { "strokeWidth": 2 }
}`,
      },
      {
        groupKey: 'edititem.vueflow.events',
        groupDescKey: 'edititem.vueflow.events_description',
        name: 'vueflow:nodeClick, vueflow:nodeDoubleClick, vueflow:edgeClick, vueflow:connect, vueflow:paneClick',
        kind: 'js',
        lang: 'javascript',
        code: `document.addEventListener('vueflow:nodeClick', (event) => {
  console.log(event.detail.node.id, event.detail.node.label);
});`,
      },
    ],
  },
  {
    key: 'echarts',
    title: 'ECharts',
    icon: 'bi bi-bar-chart-line',
    kinds: ['html', 'js'],
    contexts: ['item'],
    descKey: 'edititem.echarts.description',
    link: 'https://echarts.apache.org/en/option.html',
    entries: [
      {
        titleKey: 'edititem.global.syntax',
        lang: 'html',
        code: `<div data-echarts>
{
  "xAxis": { "type": "category", "data": [...] },
  "yAxis": { "type": "value" },
  "series": [...]
}
</div>`,
      },
      {
        descKey: 'edititem.echarts.dump',
        lang: 'nunjucks',
        code: '<div data-echarts>{{ var_option | dump }}</div>',
      },
      {
        titleKey: 'edititem.global.examples',
        lang: 'html',
        code: `<div data-echarts>
{
  "_dc": { "aspectRatio": "16/9", "maxHeight": "480px" },
  "tooltip": { "trigger": "axis" },
  "legend": {},
  "xAxis": { "type": "category", "data": ["Mon", "Tue", "Wed"] },
  "yAxis": { "type": "value" },
  "series": [
    { "name": "OK", "type": "bar", "stack": "total", "data": [12, 18, 9] },
    { "name": "KO", "type": "bar", "stack": "total", "data": [2, 1, 4] }
  ]
}
</div>`,
      },
      { groupKey: 'edititem.echarts.sizing', groupDescKey: 'edititem.echarts.sizing_description', name: 'aspectRatio', descKey: 'edititem.echarts.sizing_aspect', lang: 'json', code: '{ "_dc": { "aspectRatio": "16/9", "maxHeight": "600px" } }' },
      { name: 'height', descKey: 'edititem.echarts.sizing_fixed', lang: 'json', code: '{ "_dc": { "height": "320px" } }' },
      { name: 'renderer', descKey: 'edititem.echarts.renderer', lang: 'json', code: '{ "_dc": { "renderer": "svg" } }' },
      {
        groupKey: 'edititem.echarts.events',
        groupDescKey: 'edititem.echarts.events_description',
        name: 'echarts:click, echarts:dblclick, echarts:legendselectchanged, echarts:datazoom',
        kind: 'js',
        lang: 'javascript',
        code: `document.querySelector('#mychart').addEventListener('echarts:click', (event) => {
  console.log(event.detail.params.name, event.detail.params.value);
});`,
      },
      {
        name: 'echarts:ready',
        descKey: 'edititem.echarts.ready',
        kind: 'js',
        lang: 'javascript',
        code: `document.querySelector('#mychart').addEventListener('echarts:ready', (event) => {
  event.detail.chart.setOption({
    tooltip: { valueFormatter: (value) => value + ' %' },
  });
});`,
      },
    ],
  },
  {
    key: 'bootstrap',
    title: 'Bootstrap',
    icon: 'bi bi-bootstrap',
    kinds: ['html'],
    contexts: ['item'],
    descKey: 'edititem.bootstrap.description',
    link: 'https://getbootstrap.com/docs/5.3/getting-started/introduction/',
    entries: [],
  },
  {
    key: 'javascript',
    title: 'JavaScript',
    icon: 'bi bi-filetype-js',
    kinds: ['js'],
    contexts: ['item'],
    descKey: 'edititem.javascript.description',
    link: 'https://www.w3schools.com/js/default.asp',
    entries: [],
  },
];

/**
 * Rubriques visibles pour un écran : filtrées par contexte et par liste
 * autorisée, les rubriques du fichier ouvert (`kind`) en premier.
 */
export function topicsFor({ context = 'item', sections = null, kind = null } = {}) {
  const visible = helpTopics
    .filter((topic) => topic.contexts.includes(context))
    .filter((topic) => !sections?.length || sections.includes(topic.key))
    .map((topic) => ({
      ...topic,
      entries: topic.entries.filter((entry) => !entry.contexts || entry.contexts.includes(context)),
    }));

  if (!kind) return visible;

  // Tri stable : l'ordre d'origine est conservé dans chaque groupe.
  return [
    ...visible.filter((topic) => topic.kinds.includes(kind)),
    ...visible.filter((topic) => !topic.kinds.includes(kind)),
  ];
}
