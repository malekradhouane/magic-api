const test = require('node:test')
const assert = require('node:assert/strict')
const { mkdtemp, rm } = require('node:fs/promises')
const { join } = require('node:path')
const { tmpdir } = require('node:os')
const sharp = require('sharp')
const resize = require('./resize.cjs')

test('WebP sizes respect EXIF orientation, strip metadata and never upscale', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'product-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const input = await sharp({ create: { width: 1600, height: 1200, channels: 3, background: 'red' } })
    .jpeg().withMetadata({ orientation: 6 }).toBuffer()
  await resize(input, dir)
  for (const size of [160, 480, 960, 1600]) {
    const meta = await sharp(join(dir, size + '.webp')).metadata()
    assert.equal(meta.format, 'webp')
    assert.equal(meta.width, Math.min(1200, size))
    assert.equal(meta.height, Math.round(meta.width * 4 / 3))
    assert.equal(meta.exif, undefined)
  }
  await assert.rejects(resize(Buffer.from('invalid'), dir))
})
