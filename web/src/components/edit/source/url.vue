<script setup>
import { computed, inject, nextTick, ref, reactive, watch } from "vue";
import { COMMON_HEADERS, normalizeUrlParameters } from '@/utils/urlSource.js';
import Codemirror from "codemirror-editor-vue3";
import { useActiveTheme } from '../../../utils/useActiveTheme.js';
import "codemirror/addon/display/placeholder.js";
import "codemirror/mode/javascript/javascript.js";
import 'codemirror/mode/jinja2/jinja2';
import "codemirror/addon/edit/matchbrackets.js";
import "codemirror/addon/edit/closebrackets.js";

const parameters = inject('parameters');

CodeMirror.defineMode('jinja2-json', function (config) {
  return CodeMirror.multiplexingMode(
    CodeMirror.getMode(config, "application/json"), {
    open: /\{[%#{]/, close: /[%#}]\}/,
    mode: CodeMirror.getMode(config, "jinja2"),
    parseDelimiters: true
  });
});

const cmOptions = reactive({
  mode: "jinja2-json",
  theme: "default",
  lineWrapping: true,
  autoCloseBrackets: true,
  matchBrackets: true,
  indentWithTabs: false,
  extraKeys: {
    "Shift-Tab": "indentLess"
  }
});

const source = inject('source');

// Le parent normalise déjà une source chargée ; ceci couvre le passage au type
// URL en cours d'édition.
if (!source.value.parameters) {
  source.value.parameters = {};
}
source.value.parameters.url = normalizeUrlParameters(source.value.parameters.url);

const headerList = ref(null);
const showPassword = ref(false);
const showSecretKey = ref(false);

const addHeader = async () => {
  source.value.parameters.url.headers.push({ key: '', value: '' });
  await nextTick();
  headerList.value?.querySelector('li:last-child input')?.focus();
};

const removeHeader = (index) => {
  source.value.parameters.url.headers.splice(index, 1);
};

const hasHeaders = computed(() => source.value.parameters.url.headers.length > 0);

const { activeTheme } = useActiveTheme(parameters);

watch(activeTheme, (theme) => {
  cmOptions.theme = theme === "dark" ? "material" : "default";
}, { immediate: true });
</script>

<template>
  <div class="adm-form source-url-editor">
    <label class="adm-field">
      <span class="adm-label">URL</span>
      <input id="InputURL" v-model="source.path" type="text" class="adm-input adm-mono"
        placeholder="https://api.example.com/data" autocomplete="off" spellcheck="false">
    </label>

    <div class="adm-form-row">
      <div class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.method') }}</span>
        <div class="adm-filters">
          <button v-for="method in ['GET', 'POST']" :key="method" type="button"
            :class="{ 'is-active': source.parameters.url.method === method }"
            :aria-pressed="source.parameters.url.method === method" @click="source.parameters.url.method = method">
            {{ method }}
          </button>
        </div>
      </div>
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.proxy') }}</span>
        <input id="InputProxy" v-model="source.parameters.url.proxy" type="text" class="adm-input adm-mono"
          placeholder="http://proxyname:proxyport" autocomplete="off" spellcheck="false">
      </label>
    </div>

    <label class="adm-switch">
      <input id="InputSkipverify" v-model="source.parameters.url.skipverify" type="checkbox">
      <span class="adm-switch-track"></span>
      <span class="adm-switch-label">{{ $t('editsource.url.skipverify') }}</span>
    </label>

    <div v-if="source.parameters.url.method === 'POST'" class="adm-field">
      <span class="adm-label">{{ $t('editsource.url.data') }}</span>
      <div class="source-inline-editor-wrap">
        <Codemirror v-model:value="source.parameters.url.data" :options="cmOptions" height="100%" />
      </div>
    </div>

    <div class="adm-label-row">
      <h3 class="adm-subtitle flex-grow-1">
        {{ $t('editsource.url.headers') }}
        <span class="adm-count">{{ source.parameters.url.headers.length }}</span>
      </h3>
      <button type="button" class="adm-btn is-soft" @click="addHeader">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ $t('editsource.url.add_header') }}
      </button>
    </div>
    <p v-if="!hasHeaders" class="adm-none">{{ $t('global.no_headers_hint') }}</p>
    <ul v-else ref="headerList" class="adm-kv is-editable">
      <li v-for="(header, index) in source.parameters.url.headers" :key="index">
        <input v-model="header.key" type="text" class="adm-input adm-mono" list="source-url-header-names"
          :placeholder="$t('editsource.url.key')" :aria-label="$t('editsource.url.key')" autocomplete="off"
          spellcheck="false">
        <input v-model="header.value" type="text" class="adm-input adm-mono"
          :placeholder="$t('editsource.url.value')" :aria-label="$t('editsource.url.value')" autocomplete="off"
          spellcheck="false" @keyup.enter="addHeader">
        <button type="button" class="adm-action is-danger" :title="$t('global.remove')"
          :aria-label="$t('global.remove')" @click="removeHeader(index)">
          <i class="bi bi-trash3" aria-hidden="true"></i>
        </button>
      </li>
    </ul>
    <datalist id="source-url-header-names">
      <option v-for="name in COMMON_HEADERS" :key="name" :value="name"></option>
    </datalist>

    <div class="adm-label-row">
      <h3 class="adm-subtitle flex-grow-1">{{ $t('editsource.url.authentication') }}</h3>
      <label class="adm-switch">
        <input id="InputAuthentication" v-model="source.parameters.url.authentication.enabled" type="checkbox">
        <span class="adm-switch-track"></span>
        <span class="adm-switch-label">{{ $t('editsource.url.enable') }}</span>
      </label>
    </div>
    <div v-if="source.parameters.url.authentication.enabled" class="adm-form-row">
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.username') }}</span>
        <input id="InputUser" v-model="source.parameters.url.authentication.user" type="text" class="adm-input"
          autocomplete="off">
      </label>
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.password') }}</span>
        <span class="adm-input-group">
          <input id="InputPassword" v-model="source.parameters.url.authentication.password"
            :type="showPassword ? 'text' : 'password'" class="adm-input" autocomplete="new-password">
          <button type="button" class="adm-btn is-plain" :aria-pressed="showPassword"
            :title="showPassword ? $t('editsource.url.hide_value') : $t('editsource.url.show_value')"
            :aria-label="showPassword ? $t('editsource.url.hide_value') : $t('editsource.url.show_value')"
            @click.prevent="showPassword = !showPassword">
            <i :class="showPassword ? 'bi bi-eye-slash' : 'bi bi-eye'" aria-hidden="true"></i>
          </button>
        </span>
      </label>
    </div>

    <div class="adm-label-row">
      <h3 class="adm-subtitle flex-grow-1">AWS Signature v4</h3>
      <label class="adm-switch">
        <input id="InputAwsAuthEnabled" v-model="source.parameters.url.aws_auth.enabled" type="checkbox">
        <span class="adm-switch-track"></span>
        <span class="adm-switch-label">{{ $t('editsource.url.enable') }}</span>
      </label>
    </div>
    <div v-if="source.parameters.url.aws_auth.enabled" class="adm-form-row">
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.ak') }}</span>
        <input id="InputAwsAccessKey" v-model="source.parameters.url.aws_auth.access_key" type="text"
          class="adm-input adm-mono" placeholder="AKIAIOSFODNN7EXAMPLE" autocomplete="off" spellcheck="false">
      </label>
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.sk') }}</span>
        <span class="adm-input-group">
          <input id="InputAwsSecretKey" v-model="source.parameters.url.aws_auth.secret_key"
            :type="showSecretKey ? 'text' : 'password'" class="adm-input adm-mono" autocomplete="new-password">
          <button type="button" class="adm-btn is-plain" :aria-pressed="showSecretKey"
            :title="showSecretKey ? $t('editsource.url.hide_value') : $t('editsource.url.show_value')"
            :aria-label="showSecretKey ? $t('editsource.url.hide_value') : $t('editsource.url.show_value')"
            @click.prevent="showSecretKey = !showSecretKey">
            <i :class="showSecretKey ? 'bi bi-eye-slash' : 'bi bi-eye'" aria-hidden="true"></i>
          </button>
        </span>
      </label>
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.region') }}</span>
        <input id="InputAwsRegion" v-model="source.parameters.url.aws_auth.region" type="text"
          class="adm-input adm-mono" placeholder="us-east-1" autocomplete="off" spellcheck="false">
      </label>
      <label class="adm-field">
        <span class="adm-label">{{ $t('editsource.url.service') }}</span>
        <input id="InputAwsService" v-model="source.parameters.url.aws_auth.service" type="text"
          class="adm-input adm-mono" placeholder="s3" autocomplete="off" spellcheck="false">
      </label>
    </div>
  </div>
</template>