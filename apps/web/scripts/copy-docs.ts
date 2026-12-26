// Copia o contrato e o Scalar para public/docs, evitando depender de CDN.
const out = new URL('../public/docs/', import.meta.url)
const contract = new URL('../../../packages/contracts/openapi.yaml', import.meta.url)
const scalar = Bun.resolveSync('@scalar/api-reference/package.json', import.meta.dir)

await Bun.write(new URL('openapi.yaml', out), Bun.file(contract))
await Bun.write(new URL('scalar.js', out), Bun.file(scalar.replace(/package\.json$/, 'dist/browser/standalone.js')))
export {}
