import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const output = resolve(root, 'public/ocr')
const core = resolve(root, 'node_modules/tesseract.js-core')
const data = resolve(root, 'node_modules/@tesseract.js-data')
const packageInfo = path => JSON.parse(readFileSync(path, 'utf8'))
const coreFiles = ['tesseract-core-lstm.wasm.js', 'tesseract-core-simd-lstm.wasm.js']

rmSync(output, { recursive: true, force: true })
mkdirSync(output, { recursive: true })
for (const file of coreFiles) cpSync(resolve(core, file), resolve(output, file))
cpSync(resolve(root, 'vendor/tesseract-worker-6.0.1.min.js'), resolve(output, 'worker.min.js'))
mkdirSync(resolve(output, 'lang'), { recursive: true })
cpSync(
  resolve(data, 'rus', '4.0.0_best_int', 'rus.traineddata.gz'),
  resolve(output, 'lang', 'rus.traineddata.gz'),
)
cpSync(resolve(root, 'node_modules/tesseract.js/LICENSE.md'), resolve(output, 'TESSERACT-LICENSE.md'))
cpSync(resolve(core, 'LICENSE'), resolve(output, 'TESSERACT-CORE-LICENSE'))
const tesseractPackage = packageInfo(resolve(root, 'node_modules/tesseract.js/package.json'))
const corePackage = packageInfo(resolve(core, 'package.json'))
const russianData = packageInfo(resolve(data, 'rus/package.json'))
writeFileSync(resolve(output, 'worker.min.js.LICENSE.txt'), `${tesseractPackage.name} ${tesseractPackage.version}; see TESSERACT-LICENSE.md.`)
writeFileSync(resolve(output, 'OCR-NOTICES.txt'), [
  `${tesseractPackage.name} ${tesseractPackage.version}: ${tesseractPackage.license} License.`,
  `${corePackage.name} ${corePackage.version}: ${corePackage.license} License.`,
  `${russianData.name} ${russianData.version} Russian traineddata: ${russianData.license} License.`,
  'Source: https://github.com/naptha/tessdata',
].join('\n'))

const visionPackage = resolve(root, 'node_modules/@mediapipe/tasks-vision/wasm')
const visionOutput = resolve(output, 'vision')
mkdirSync(visionOutput)
for (const file of [
  'vision_wasm_internal.js', 'vision_wasm_internal.wasm',
  'vision_wasm_nosimd_internal.js', 'vision_wasm_nosimd_internal.wasm',
]) cpSync(resolve(visionPackage, file), resolve(visionOutput, file))
