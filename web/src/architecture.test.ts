/// <reference types="node" />
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'

const root = join(process.cwd(), 'src')

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? walk(path) : [path]
  })
}

function sourceFiles(): { rel: string; text: string }[] {
  return walk(root)
    .filter((path) => /\.(ts|tsx)$/.test(path) && !/\.test\.(ts|tsx)$/.test(path))
    .map((path) => ({ rel: relative(root, path).replaceAll('\\', '/'), text: readFileSync(path, 'utf8') }))
}

describe('frontend architecture', () => {
  const files = sourceFiles()

  it('keeps HTTP, query keys and URL building in their shared modules', () => {
    for (const { rel, text } of files) {
      if (rel !== 'api/client.ts') expect(text, `${rel} calls fetch() directly`).not.toMatch(/\bfetch\s*\(/)
      if (rel !== 'api/queries.ts') expect(text, `${rel} defines a query option`).not.toMatch(/\b(?:infinite)?[Qq]ueryOptions\s*\(/)
      if (rel !== 'api/queries.ts') expect(text, `${rel} defines a query key`).not.toMatch(/\bqueryKey\s*:/)
      if (rel !== 'api/queries.ts' && rel !== 'api/client.ts')
        expect(text, `${rel} calls the API directly`).not.toMatch(/\bapi\.(?:get|post|put|patch|del|upload)\b/)
      if (rel !== 'router.ts' && rel !== 'api/client.ts')
        expect(text, `${rel} builds a query string by hand`).not.toMatch(/\bnew URLSearchParams\s*\(/)
    }
  })

  it('uses named exports only', () => {
    for (const { rel, text } of files) {
      expect(text, `${rel} has a default export`).not.toMatch(/^\s*export\s+default\b/m)
    }
  })

  it('registers every route file in App.tsx', () => {
    const app = readFileSync(join(root, 'App.tsx'), 'utf8')
    const lazyImports = [...app.matchAll(/const (\w+) = lazy\(\(\) => import\('([^']+)'\)\.then\(\(\{ \1 \}\) => \(\{ default: \1 \}\)\)\)/g)]
    for (const name of readdirSync(join(root, 'routes'))) {
      if (!name.endsWith('.tsx') || name.includes('.test.')) continue
      const base = name.slice(0, -'.tsx'.length)
      const spec = `./routes/${base}`
      const escaped = spec.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      const match = app.match(new RegExp(`import\\s*\\{([^}]+)\\}\\s*from\\s*'${escaped}'`))
      const lazyMatch = lazyImports.find(([, , path]) => path === spec)
      const imports = match?.[1] ?? lazyMatch?.[1] ?? ''
      expect(imports, `${name} has no named import`).not.toBe('')
      const used = imports
        .split(',')
        .map((part) => part.trim().split(/\s+as\s+/).pop()!)
        .some((component) => app.includes(`<${component}`) || app.includes(`component={${component}}`))
      expect(used, `${name} is imported but not used in a <Route>`).toBe(true)
    }
  })

  it('keeps raw colors out of CSS Modules', () => {
    for (const path of walk(root)) {
      if (!path.endsWith('.module.css')) continue
      const css = readFileSync(path, 'utf8')
      expect(css, `${relative(root, path)} hard-codes a color`).not.toMatch(/#[0-9a-f]{3,8}\b|\brgba?\s*\(|\bhsla?\s*\(/i)
    }
  })
})
