<script setup>
import { computed, inject, watch, reactive } from "vue";
import Codemirror from "codemirror-editor-vue3";
import { useActiveTheme } from '../../../utils/useActiveTheme.js';
// placeholder
import "codemirror/addon/display/placeholder.js";
// language
import "codemirror/addon/mode/multiplex";
import "codemirror/mode/sql/sql.js";
import 'codemirror/mode/jinja2/jinja2'; // Mode Jinja2
// theme
import "codemirror/theme/material.css";

CodeMirror.defineMode('jinja2-sql', function (config) {
    return CodeMirror.multiplexingMode(
        CodeMirror.getMode(config, "sql"), {
        open: /\{[%#{]/, close: /[%#}]\}/,
        mode: CodeMirror.getMode(config, "jinja2"),
        parseDelimiters: true
    });
});

const parameter = inject('parameters');
const source = inject('source');

// Syntaxe attendue par type de base, affichée sous le champ.
const CONNECTION_EXAMPLES = {
    mysql: ['user:password@tcp(localhost:3306)/dbname', '[username[:password]@][protocol[(address)]]/dbname[?param1=value1&...]'],
    sqlite: ['/path/to/dbname.sqlite'],
    postgres: ['user=youruser password=yourpassword dbname=yourdbname sslmode=disable host=localhost port=5432'],
};
const examples = computed(() => CONNECTION_EXAMPLES[source.value.type] || []);

const cmOptions = reactive({
    mode: "jinja2-sql", // Language mode
    theme: "default", // Theme
    tabSize: 2,
    lineWrapping: true,
})

function change() {

}

const { activeTheme } = useActiveTheme(parameter);

watch(activeTheme, (theme) => {
    cmOptions.theme = theme === "dark" ? "material" : "default";
}, { immediate: true });
</script>

<template>
  <div class="adm-form source-database-editor">
    <div class="adm-field">
      <label class="adm-label" for="InputFile">{{ $t('editsource.database.connection') }}</label>
      <input id="InputFile" v-model="source.path" type="text" class="adm-input adm-mono" aria-describedby="FileHelp"
        :placeholder="examples[0]" autocomplete="off" spellcheck="false">
      <div v-if="examples.length" id="FileHelp" class="adm-help">
        {{ $t('editsource.database.helper') }}
        <div class="source-db-example mt-1">
          <code v-for="example in examples" :key="example">{{ example }}</code>
        </div>
      </div>
    </div>

    <div v-if="parameter?.name" class="adm-field">
      <span class="adm-label">{{ $t('editsource.database.query') }}</span>
      <div class="source-editor-wrap source-editor-wrap-database">
        <Codemirror v-model:value="source.query" :options="cmOptions" height="100%" placeholder="SELECT * FROM table..."
          @change="change" />
      </div>
      <p class="adm-help">
        {{ $t('editsource.database.param_hint') }} <code v-pre>{{ get.name[0] | param }}</code>
      </p>
    </div>
  </div>
</template>