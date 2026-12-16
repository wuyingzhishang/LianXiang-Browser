import { createPrivateKey, createPublicKey, sign } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'

const path = process.argv[2]
const signed = readFileSync(path, 'utf8')
const pinned = readFileSync(new URL('../../backend/update_public_key.txt', import.meta.url), 'utf8').trim()
if (!pinned || !process.env.LX_UPDATE_SIGNING_KEY) throw new Error('Missing signing key or pinned public key')
const key = createPrivateKey(process.env.LX_UPDATE_SIGNING_KEY)
const jwk = createPublicKey(key).export({ format: 'jwk' })
if (key.asymmetricKeyType !== 'ed25519' || Buffer.from(jwk.x, 'base64url').toString('base64') !== pinned) {
  throw new Error('Signing key does not match the client public key')
}
const signature = sign(null, Buffer.from(signed), key).toString('base64')
writeFileSync(path, JSON.stringify({ ...JSON.parse(signed), signed, signature }))
