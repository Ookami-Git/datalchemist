<script setup>
import { inject } from "vue";

const source = inject('source');

</script>

<template>
  <label class="adm-field source-execute-editor">
    <span class="adm-label">{{ $t('editsource.execute.path') }}</span>
    <input id="InputFile" v-model="source.path" type="text" class="adm-input adm-mono" aria-describedby="ExecuteHelp"
      placeholder="sh /path/to/script.sh" autocomplete="off" spellcheck="false">
    <span id="ExecuteHelp" class="adm-help">{{ $t('editsource.execute.helper') }}</span>
  </label>
</template>