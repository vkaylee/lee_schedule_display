import { strict as assert } from 'node:assert';
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import {
  LANGUAGE_STORAGE_KEY,
  detectBrowserLanguage,
  loadInitialLanguage,
  normalizeLanguage,
  saveLanguagePreference,
  translate,
} from './i18n.js';

const sourceDirectory = dirname(fileURLToPath(import.meta.url));
const catalog = readFileSync(join(sourceDirectory, 'i18n.js'), 'utf8');
const englishKeys = new Set([...catalog.matchAll(/'([^']+)':/g)].map(([, key]) => key));
for (const key of englishKeys) {
  const value = translate('', key, 'zh-CN');
  assert.ok(typeof value === 'string' && value.trim(), `empty zh-CN translation: ${key}`);
}
assert.equal(translate('你好', 'Hello', 'vi'), '你好');
assert.equal(translate('你好', 'Hello', 'en'), 'Hello');
assert.equal(translate('xin chào', 'Hello', 'unsupported'), 'xin chào');
assert.equal(translate('你好', 'Sign in', 'zh-CN'), '登录');
assert.equal(translate('xin chào', 'Signing in…', 'zh-CN'), '正在登录…');
assert.equal(translate('xin chào', 'Untranslated test probe', 'zh-CN'), 'Untranslated test probe');

const scanFiles = [
  ...readdirSync(sourceDirectory).filter(name => name.endsWith('.svelte')).map(name => join(sourceDirectory, name)),
  ...readdirSync(join(sourceDirectory, 'widgets')).filter(name => name.endsWith('.svelte') || name === 'registry.js').map(name => join(sourceDirectory, 'widgets', name)),
];
for (const file of scanFiles) {
  const source = readFileSync(file, 'utf8');
  const englishPhrases = [
    ...[...source.matchAll(/(?:\bt|\bsetMessage|\btranslate)\(\s*'((?:\\.|[^'])*)'\s*,\s*'((?:\\.|[^'])*)'\s*[,)]/g)].map(([, , english]) => english),
    ...[...source.matchAll(/\['((?:\\.|[^'])*)',\s*'((?:\\.|[^'])*)'\]/g)].filter(([, first, second]) => first !== 'en' && second !== 'zh-CN').map(([, , english]) => english),
  ];
  for (const english of englishPhrases) {
    assert.ok(englishKeys.has(english), `${file} missing zh-CN translation for: ${english}`);
  }
}

assert.equal(normalizeLanguage('vi'), 'vi');
assert.equal(normalizeLanguage('vi-VN'), 'vi');
assert.equal(normalizeLanguage('EN_us'), 'en');
assert.equal(normalizeLanguage('zh'), 'zh-CN');
assert.equal(normalizeLanguage('zh-Hans-CN'), 'zh-CN');
assert.equal(normalizeLanguage('fr-FR'), null);
assert.equal(normalizeLanguage(''), null);
assert.equal(normalizeLanguage(null), null);

assert.equal(detectBrowserLanguage({ languages: ['fr-FR', 'vi-VN'], language: 'en-US' }), 'vi');
assert.equal(detectBrowserLanguage({ languages: ['zh-Hans', 'en-US'], language: 'vi-VN' }), 'zh-CN');
assert.equal(detectBrowserLanguage({ languages: ['ja-JP', 'ko-KR'], language: 'fr-FR' }), 'en');
assert.equal(detectBrowserLanguage({ language: 'vi' }), 'vi');
assert.equal(detectBrowserLanguage(null), 'en');

const memoryStore = new Map();
const fakeStorage = {
  getItem: (key) => memoryStore.get(key) ?? null,
  setItem: (key, value) => memoryStore.set(key, value),
};
assert.equal(loadInitialLanguage(fakeStorage, { languages: ['vi-VN'] }), 'vi');
assert.equal(loadInitialLanguage(fakeStorage, { languages: ['ja-JP'] }), 'en');
saveLanguagePreference('zh-CN', fakeStorage);
assert.equal(fakeStorage.getItem(LANGUAGE_STORAGE_KEY), 'zh-CN');
assert.equal(loadInitialLanguage(fakeStorage, { languages: ['vi-VN'] }), 'zh-CN');
fakeStorage.setItem(LANGUAGE_STORAGE_KEY, 'fr-FR');
assert.equal(loadInitialLanguage(fakeStorage, { languages: ['vi-VN'] }), 'vi');
saveLanguagePreference('invalid', fakeStorage);
assert.equal(fakeStorage.getItem(LANGUAGE_STORAGE_KEY), 'fr-FR');

const throwingStorage = {
  getItem: () => { throw new Error('blocked'); },
  setItem: () => { throw new Error('blocked'); },
};
assert.equal(loadInitialLanguage(throwingStorage, { language: 'zh-CN' }), 'zh-CN');
saveLanguagePreference('vi', throwingStorage);

