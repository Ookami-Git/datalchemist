import test from 'node:test';
import assert from 'node:assert/strict';

import { parseChartConfig, DEFAULT_RENDERER } from './echartsConfig.js';
import { DEFAULT_HEIGHT_PX, DEFAULT_MIN_HEIGHT_PX } from './vueFlowSize.js';

test('parseChartConfig passes the ECharts option through untouched', () => {
  const option = {
    backgroundColor: '#fff',
    xAxis: { type: 'category', data: ['a', 'b'] },
    yAxis: { type: 'value' },
    series: [{ type: 'bar', data: [1, 2], label: { show: true, formatter: '{c}' } }],
  };

  const { config } = parseChartConfig(JSON.stringify(option));

  // Aucun mapping manuel : toutes les options de la lib restent disponibles.
  assert.deepEqual(config.option, option);
});

test('parseChartConfig strips the island key from the option', () => {
  const { config } = parseChartConfig(
    JSON.stringify({ _dc: { height: '320px' }, series: [{ type: 'pie', data: [] }] })
  );

  assert.equal('_dc' in config.option, false);
  assert.deepEqual(config.option.series, [{ type: 'pie', data: [] }]);
});

test('parseChartConfig defaults to a transparent background', () => {
  assert.equal(parseChartConfig('{"series":[]}').config.option.backgroundColor, 'transparent');
  assert.equal(
    parseChartConfig('{"backgroundColor":"#123456","series":[]}').config.option.backgroundColor,
    '#123456'
  );
});

test('parseChartConfig uses a fixed default height without sizing', () => {
  const { config } = parseChartConfig('{"series":[]}');

  assert.equal(config.sizing.mode, 'fixed');
  assert.equal(config.sizing.fixedHeight, DEFAULT_HEIGHT_PX);
  assert.equal(config.renderer, DEFAULT_RENDERER);
});

test('parseChartConfig reads the sizing from the island key', () => {
  const fixed = parseChartConfig({ _dc: { height: 250 } }).config.sizing;
  assert.equal(fixed.mode, 'fixed');
  assert.equal(fixed.fixedHeight, 250);

  const aspect = parseChartConfig({ _dc: { aspectRatio: '16/9', maxHeight: '600px' } }).config.sizing;
  assert.equal(aspect.mode, 'aspect');
  assert.equal(aspect.aspectRatio, 16 / 9);
  assert.equal(aspect.minHeight, DEFAULT_MIN_HEIGHT_PX);
  assert.equal(aspect.maxHeight, 600);
});

test('parseChartConfig ignores sizing keys placed outside the island key', () => {
  // `height` à la racine n'est pas une option ECharts connue, mais ce n'est pas
  // à l'îlot de l'interpréter : seul `_dc` pilote le dimensionnement.
  const { config } = parseChartConfig({ height: 123, series: [] });

  assert.equal(config.sizing.fixedHeight, DEFAULT_HEIGHT_PX);
  assert.equal(config.option.height, 123);
});

test('parseChartConfig falls back to a fixed height for "fill"', () => {
  const { config } = parseChartConfig({ _dc: { height: 'fill' } });

  assert.equal(config.sizing.mode, 'fixed');
  assert.equal(config.sizing.fixedHeight, DEFAULT_HEIGHT_PX);
});

test('parseChartConfig validates the renderer', () => {
  assert.equal(parseChartConfig({ _dc: { renderer: 'SVG' } }).config.renderer, 'svg');
  assert.equal(parseChartConfig({ _dc: { renderer: 'webgl' } }).config.renderer, DEFAULT_RENDERER);
});

test('parseChartConfig accepts an already parsed object without mutating it', () => {
  const raw = { _dc: { height: 200 }, series: [] };
  const { config } = parseChartConfig(raw);

  assert.deepEqual(raw, { _dc: { height: 200 }, series: [] });
  assert.equal(config.sizing.fixedHeight, 200);
});

test('parseChartConfig reports unusable configurations', () => {
  assert.equal(parseChartConfig('   ').error, 'empty configuration');
  assert.match(parseChartConfig('{ series: [').error, /^invalid JSON/);
  assert.equal(parseChartConfig('[1,2]').error, 'configuration must be a JSON object');
  assert.equal(parseChartConfig('null').error, 'configuration must be a JSON object');
  assert.equal(parseChartConfig('{"_dc":"400px"}').error, '"_dc" must be a JSON object');
  assert.equal(parseChartConfig('{"_dc":[]}').error, '"_dc" must be a JSON object');
});
