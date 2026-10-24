var __spreadArray = (this && this.__spreadArray) || function (to, from, pack) {
    if (pack || arguments.length === 2) for (var i = 0, l = from.length, ar; i < l; i++) {
        if (ar || !(i in from)) {
            if (!ar) ar = Array.prototype.slice.call(from, 0, i);
            ar[i] = from[i];
        }
    }
    return to.concat(ar || Array.prototype.slice.call(from));
};
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import path from 'path';
// Defaults are the local dev stack; the E2E suite overrides them via env
// (VITE_DEV_PORT / VITE_PROXY_TARGET, and VITE_CACHE_DIR for a test slot other than 0).
var devPort = Number(process.env.VITE_DEV_PORT) || 35173;
var apiTarget = process.env.VITE_PROXY_TARGET || 'http://localhost:38010';
// Vitest only: rewrite barrel imports from '@mui/icons-material' to per-icon paths,
// otherwise loading the ~10k-module barrel takes over a minute per test run.
var iconPathImports = {
    name: 'test-icons-path-imports',
    enforce: 'pre',
    transform: function (code, id) {
        if (!/\.tsx?$/.test(id) || id.includes('node_modules'))
            return null;
        var re = /import\s*\{([^}]+)\}\s*from\s*'@mui\/icons-material'/g;
        if (!re.test(code))
            return null;
        re.lastIndex = 0;
        return code.replace(re, function (_m, names) {
            return names
                .split(',')
                .map(function (n) { return n.trim(); })
                .filter(Boolean)
                .map(function (n) {
                var _a = n.split(/\s+as\s+/), name = _a[0], alias = _a[1];
                return "import ".concat(alias !== null && alias !== void 0 ? alias : name, " from '@mui/icons-material/").concat(name, "'");
            })
                .join('\n');
        });
    },
};
export default defineConfig({
    cacheDir: process.env.VITE_CACHE_DIR || 'node_modules/.vite',
    // The favicons. Not `public`: the app has routes under /public/ (offer, exam, interview feedback), and Vite warns about
    // every request to a /public/ address when a directory of that name exists.
    publicDir: 'static',
    plugins: __spreadArray([react()], (process.env.VITEST ? [iconPathImports] : []), true),
    resolve: {
        alias: {
            '@': path.resolve(__dirname, './src'),
        },
    },
    test: {
        environment: 'jsdom',
        globals: false,
        setupFiles: ['src/test/setup.ts'],
        include: ['src/**/*.test.{ts,tsx}'],
        css: false,
        testTimeout: 20000, // heavy dialog tests pass in 2-3s alone but exceed 5s when the gate runs on a loaded machine
    },
    server: {
        port: devPort,
        strictPort: true,
        host: true,
        allowedHosts: true,
        proxy: {
            '/api': {
                target: apiTarget,
                changeOrigin: true,
            },
        },
    },
});
