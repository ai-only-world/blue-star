import { build } from 'esbuild'
await build({
  entryPoints: ['native/main.ts', 'native/preload.ts'],
  outdir: 'dist/native',
  outExtension: { '.js': '.cjs' },
  platform: 'node',
  format: 'cjs',
  target: 'node22',
  bundle: true,
  external: ['electron'],
  conditions: ['development'],
})
