import js from '@eslint/js';
import stylistic from '@stylistic/eslint-plugin';
import boundaries from 'eslint-plugin-boundaries';
import reactHooks from 'eslint-plugin-react-hooks';
import simpleImportSort from 'eslint-plugin-simple-import-sort';
import tseslint from 'typescript-eslint';

// Each layer may import only from the layers below it.
const layers = ['core', 'app', 'widgets', 'features', 'entities', 'shared'];
const isSliced = (layer) => layer !== 'core' && layer !== 'shared';

export default tseslint.config(
  { ignores: ['dist', 'node_modules', 'test-results'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  stylistic.configs.customize({ semi: true, quotes: 'single', braceStyle: '1tbs', arrowParens: true }),
  {
    files: ['src/**/*.{ts,tsx}'],
    plugins: { boundaries, 'react-hooks': reactHooks, 'simple-import-sort': simpleImportSort },
    settings: {
      'import/resolver': { typescript: { project: './tsconfig.app.json' } },
      'boundaries/elements': layers.map((type) => (
        isSliced(type)
          ? { type, pattern: `src/${type}/*`, capture: ['slice'] }
          : { type, pattern: `src/${type}` }
      )),
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'simple-import-sort/imports': 'error',
      'simple-import-sort/exports': 'error',
      'boundaries/dependencies': ['error', {
        default: 'disallow',
        policies: layers.map((type, index) => ({
          from: { element: { type } },
          allow: layers
            .slice(isSliced(type) ? index + 1 : index)
            .map((lower) => ({ to: { element: { type: lower } } })),
        })),
      }],
      '@stylistic/multiline-ternary': 'off',
      '@stylistic/jsx-one-expression-per-line': 'off',
    },
  },
);
