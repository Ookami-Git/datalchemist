<script setup>
import { inject } from "vue";

const source = inject('source');

</script>

<template>
  <label class="adm-field source-file-editor">
    <span class="adm-label">{{ $t('editsource.file.path') }}</span>
    <input id="InputFile" v-model="source.path" type="text" class="adm-input adm-mono" aria-describedby="FileHelp"
      placeholder="/path/to/file.json" autocomplete="off" spellcheck="false">
    <span id="FileHelp" class="adm-help">{{ $t('editsource.file.helper') }}</span>
  </label>
</template>