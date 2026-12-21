const sharp = require('sharp')
const { join } = require('node:path')
sharp.cache(false)
sharp.concurrency(1)

async function resize(input, directory) {
  const image = sharp(input, { limitInputPixels: 25000000, failOn: 'error' })
  const { format, pages = 1 } = await image.metadata()
  if (!['jpeg', 'png', 'webp'].includes(format) || pages !== 1) {
    throw new Error('Unsupported catalogue image')
  }
  for (const width of [160, 480, 960, 1600]) {
    await image.clone().rotate().resize({ width, height: width * 2, fit: 'inside', withoutEnlargement: true })
      .webp({ quality: width === 160 ? 76 : 84 })
      .toFile(join(directory, width + '.webp'))
  }
}

if (require.main === module) {
  resize(process.argv[2], process.argv[3]).catch(error => {
    console.error(error.message)
    process.exitCode = 1
  })
}
module.exports = resize
