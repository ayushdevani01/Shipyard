import { defineConfig, loadConfigFromFile } from 'vite';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';
import path from 'node:path';

const require = createRequire(path.join(process.cwd(), 'package.json'));
const virtualID = 'virtual:shipyard-preview';
export default defineConfig(async (environment) => {
  const original = await loadConfigFromFile(environment, undefined, process.cwd());
  let babel;
  try { babel = require('@babel/core'); }
  catch {
    try { babel = createRequire(require.resolve('@vitejs/plugin-react'))('@babel/core'); }
    catch { /* Plain HTML starters do not need the React source transform. */ }
  }
  const inspector = {
    name: 'shipyard-preview', apply: 'serve', enforce: 'pre',
    resolveId(id) { if (id === virtualID) return '\0' + virtualID; },
    load(id) { if (id === '\0' + virtualID) return readFile(new URL('./bridge.js', import.meta.url), 'utf8'); },
    transformIndexHtml: {
      order: 'pre',
      handler(html) {
        // Map authored HTML tags as well as React JSX. Scripts are left untouched.
        let line = 1;
        const mapped = html.replace(/<script\b[^>]*>[\s\S]*?<\/script\s*>|<!--[\s\S]*?-->|<[a-z][^>]*>/gi, (tag, offset) => {
          line = html.slice(0, offset).split('\n').length;
          if (/^<(?:script|!--)/i.test(tag) || /data-locatorjs\s*=/.test(tag)) return tag;
          return tag.replace(/^(<[a-z][\w:-]*)/i, `$1 data-locatorjs="index.html:${line}:1"`);
        });
        return { html: mapped, tags: [{ tag: 'script', attrs: { type: 'module', src: '/@id/' + virtualID }, injectTo: 'body' }] };
      },
    },
    async transform(source, id) {
      const file = id.split('?')[0];
      const relative = path.relative(process.cwd(), file).replaceAll('\\', '/');
      if (!babel || relative.startsWith('../') || relative.includes('node_modules/') || relative.startsWith('.shipyard-preview/') || !/\.[jt]sx?$/.test(file) || !/<[A-Za-z]/.test(source)) return;
      const result = await babel.transformAsync(source, {
        filename: file, babelrc: false, configFile: false, sourceMaps: true,
        parserOpts: { sourceType: 'unambiguous', plugins: ['jsx', 'typescript'] },
        plugins: [({ types: t }) => ({ visitor: { JSXOpeningElement(node) {
          if (node.node.attributes.some(attr => attr.type === 'JSXAttribute' && attr.name.name === 'data-locatorjs')) return;
          const position = node.node.loc.start;
          node.node.attributes.push(t.jsxAttribute(t.jsxIdentifier('data-locatorjs'), t.stringLiteral(`${relative}:${position.line}:${position.column + 1}`)));
        } } })],
      });
      return { code: result.code, map: result.map };
    },
  };
  const config = original?.config ?? {};
  const base = process.env.SHIPYARD_PREVIEW_BASE_PATH || config.base || '/';
  return { ...config, base: base.replace(/\/+$/, '') + '/', plugins: [inspector, ...(config.plugins ?? [])] };
});
