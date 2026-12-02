import { readFile } from 'node:fs/promises'
import { gzipSync } from 'node:zlib'
import { resolve } from 'node:path'

const distDir = resolve(import.meta.dirname, '..', 'dist')
const html = await readFile(resolve(distDir, 'index.html'), 'utf8')
const entry = html.match(/<script\b[^>]*\bsrc="([^"]+\.js)"[^>]*>/)?.[1]

if (!entry) throw new Error('Production entry script not found in dist/index.html')

const entryPath = resolve(distDir, entry.replace(/^\/+/, ''))
const compressedBytes = gzipSync(await readFile(entryPath)).byteLength
const budgetBytes = 130 * 1024

console.log(`Initial JavaScript: ${(compressedBytes / 1024).toFixed(1)} KiB gzip (budget: 130 KiB)`)

if (compressedBytes > budgetBytes) {
  throw new Error(`Initial JavaScript exceeds the ${budgetBytes}-byte gzip budget`)
}
