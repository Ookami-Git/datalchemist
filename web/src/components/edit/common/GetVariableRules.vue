<script setup>
import { computed } from 'vue';
import { GET_RULE_TYPES, normalizeGetRules, withGetRule } from '@/utils/getVariables.js';
import AdminTip from '@/components/admin/ui/AdminTip.vue';

// Règles de contrôle des variables GET d'une source. Facultatives : une
// variable sans type choisi n'est pas contrôlée par le serveur.
const props = defineProps({
  // Règles enregistrées : { nom: { type, required, ... } }.
  modelValue: { type: Object, default: () => ({}) },
  strict: { type: Boolean, default: false },
  variableNames: { type: Array, default: () => [] },
  // Variables que la source utilise réellement ; les autres sont signalées.
  usedNames: { type: Array, default: () => [] },
  inputIdPrefix: { type: String, default: 'get-rule' }
});

const emit = defineEmits(['update:modelValue', 'update:strict']);

const rules = computed(() => normalizeGetRules(props.modelValue));
const ruleOf = (name) => rules.value[name] || {};
const isUsed = (name) => props.usedNames.includes(name);

function update(name, patch) {
  emit('update:modelValue', withGetRule(rules.value, name, { ...ruleOf(name), ...patch }));
}
</script>

<template>
  <div v-if="variableNames.length" class="adm-stack is-tight get-variable-rules">
    <p class="adm-subtitle">
      <i class="bi bi-shield-check" aria-hidden="true"></i>{{ $t('getVariables.rules.title') }}
      <AdminTip :text="$t('getVariables.rules.help')" />
    </p>

    <div v-for="name in variableNames" :key="name" class="get-variable-rule">
      <div class="adm-field">
        <label class="adm-label adm-mono" :for="`${inputIdPrefix}-${name}-type`">
          get.{{ name }}
          <span v-if="!isUsed(name)" class="get-variable-rule-unused">{{ $t('getVariables.rules.unused') }}</span>
        </label>
        <select :id="`${inputIdPrefix}-${name}-type`" class="adm-input" :value="ruleOf(name).type || ''"
          :title="$t('getVariables.rules.type')" @change="update(name, { type: $event.target.value })">
          <option value="">{{ $t('getVariables.rules.types.none') }}</option>
          <option v-for="type in GET_RULE_TYPES" :key="type" :value="type">
            {{ $t(`getVariables.rules.types.${type}`) }}
          </option>
        </select>
      </div>

      <template v-if="ruleOf(name).type">
        <div v-if="ruleOf(name).type === 'int' || ruleOf(name).type === 'number'" class="get-variable-rule-pair">
          <div v-for="field in ['min', 'max']" :key="field" class="adm-field">
            <label class="adm-label" :for="`${inputIdPrefix}-${name}-${field}`">{{ $t(`getVariables.rules.${field}`) }}</label>
            <input :id="`${inputIdPrefix}-${name}-${field}`" class="adm-input adm-mono" type="number"
              :step="ruleOf(name).type === 'int' ? 1 : 'any'" :value="ruleOf(name)[field] ?? ''"
              @change="update(name, { [field]: $event.target.value })">
          </div>
        </div>

        <template v-if="ruleOf(name).type === 'string'">
          <div class="get-variable-rule-pair">
            <div v-for="field in ['minLength', 'maxLength']" :key="field" class="adm-field">
              <label class="adm-label" :for="`${inputIdPrefix}-${name}-${field}`">{{ $t(`getVariables.rules.${field}`) }}</label>
              <input :id="`${inputIdPrefix}-${name}-${field}`" class="adm-input adm-mono" type="number" min="0" step="1"
                :value="ruleOf(name)[field] ?? ''" @change="update(name, { [field]: $event.target.value })">
            </div>
          </div>
          <div class="adm-field">
            <div class="adm-with-tip">
              <label class="adm-label" :for="`${inputIdPrefix}-${name}-pattern`">{{ $t('getVariables.rules.pattern') }}</label>
              <AdminTip :text="$t('getVariables.rules.pattern_help')" />
            </div>
            <input :id="`${inputIdPrefix}-${name}-pattern`" class="adm-input adm-mono" type="text" placeholder="[a-z0-9-]+"
              autocomplete="off" spellcheck="false" :value="ruleOf(name).pattern ?? ''"
              @change="update(name, { pattern: $event.target.value })">
          </div>
        </template>

        <div v-if="ruleOf(name).type === 'enum'" class="adm-field">
          <div class="adm-with-tip">
            <label class="adm-label" :for="`${inputIdPrefix}-${name}-values`">{{ $t('getVariables.rules.values') }}</label>
            <AdminTip :text="$t('getVariables.rules.values_help')" />
          </div>
          <input :id="`${inputIdPrefix}-${name}-values`" class="adm-input adm-mono" type="text" placeholder="nom, date"
            autocomplete="off" spellcheck="false" :value="(ruleOf(name).values || []).join(', ')"
            @change="update(name, { values: $event.target.value })">
          <!-- Erreur de saisie : elle reste visible, ce n'est pas une aide. -->
          <p v-if="!(ruleOf(name).values || []).length" class="adm-help get-variable-rule-warning">
            {{ $t('getVariables.rules.values_missing') }}
          </p>
        </div>

        <label class="adm-switch">
          <input type="checkbox" role="switch" :checked="ruleOf(name).required === true"
            @change="update(name, { required: $event.target.checked })">
          <span class="adm-switch-track"></span>
          <span class="adm-switch-label">{{ $t('getVariables.rules.required') }}</span>
        </label>
      </template>
    </div>

    <!-- Le (?) reste hors du <label> : un clic dessus ne bascule pas l'interrupteur. -->
    <div class="adm-with-tip">
      <label class="adm-switch">
        <input type="checkbox" role="switch" :checked="strict" @change="emit('update:strict', $event.target.checked)">
        <span class="adm-switch-track"></span>
        <span class="adm-switch-label">{{ $t('getVariables.rules.strict') }}</span>
      </label>
      <AdminTip :text="$t('getVariables.rules.strict_help')" />
    </div>
  </div>
</template>

<style scoped>
.get-variable-rule {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  padding: 0.75rem;
  border: 1px solid var(--adm-line, var(--bs-border-color));
  border-radius: 0.6rem;
}

.get-variable-rule-pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.6rem;
}

.get-variable-rule-unused {
  margin-left: 0.4rem;
  font-family: var(--bs-body-font-family);
  font-weight: 400;
  opacity: 0.7;
}

.get-variable-rule-warning {
  color: var(--bs-danger);
}
</style>
