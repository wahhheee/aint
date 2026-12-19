// 在编译结束后单独签名。签名工具只通过环境变量读取密码。
import { existsSync, mkdtempSync, renameSync, rmSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

const env = process.env
const windows = process.platform === 'win32'
const sdk = env.ANDROID_HOME || env.ANDROID_SDK_ROOT ||
  (windows && env.LOCALAPPDATA && join(env.LOCALAPPDATA, 'Android', 'Sdk'))
if (!sdk) throw new Error('请设置 ANDROID_HOME')
const tools = join(sdk, 'build-tools', '36.0.0')
const studio = 'C:/Program Files/Android/Android Studio/jbr'
const jdk = env.JAVA_HOME || (windows && existsSync(studio) && studio)
const java = jdk ? join(jdk, 'bin', windows ? 'java.exe' : 'java') : 'java'
const keystore = env.AINT_KEYSTORE
if (!keystore || !env.AINT_STORE_PASS) throw new Error('请设置 AINT_KEYSTORE 和 AINT_STORE_PASS')
const input = 'dist/aint-android-unsigned.apk'
const output = 'dist/aint-android.apk'
if (!existsSync(input)) throw new Error('请先构建未签名的正式 APK')

function run(command, args) {
  const result = spawnSync(command, args, { stdio: 'inherit' })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error('APK 签名或验证未通过')
}

function signer(...args) {
  run(java, ['--enable-native-access=ALL-UNNAMED', '-jar', join(tools, 'lib', 'apksigner.jar'), ...args])
}

const dir = mkdtempSync('dist/.sign-')
try {
  const staged = join(dir, 'aint.apk')
  signer('sign',
    '--ks', keystore, '--ks-key-alias', env.AINT_KEY_ALIAS || 'aint',
    '--ks-pass', 'env:AINT_STORE_PASS',
    '--key-pass', env.AINT_KEY_PASS ? 'env:AINT_KEY_PASS' : 'env:AINT_STORE_PASS',
    '--v4-signing-enabled', 'false',
    '--out', staged, input)
  run(join(tools, windows ? 'zipalign.exe' : 'zipalign'), ['-c', '-P', '16', '4', staged])
  signer('verify', '--verbose', '--print-certs', staged)
  renameSync(staged, output)
  console.log('已签名并验证', output)
} finally {
  rmSync(dir, { recursive: true, force: true })
}
