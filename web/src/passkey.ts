/* Passkeys (WebAuthn) in the browser. The server sends options as JSON (binary fields in base64url); the browser
 * API wants ArrayBuffers; the answer goes back as JSON. Written by hand rather than with
 * PublicKeyCredential.parseCreationOptionsFromJSON / toJSON(), which older iPhones lack. */

export type Json = Record<string, any>

export function toBytes(text: string): Uint8Array<ArrayBuffer> {
  const b64 = text.replace(/-/g, '+').replace(/_/g, '/')
  const raw = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4))
  return Uint8Array.from(raw, (c) => c.charCodeAt(0))
}

export function toText(data: ArrayBuffer | ArrayBufferView): string {
  const bytes = data instanceof ArrayBuffer ? new Uint8Array(data) : new Uint8Array(data.buffer, data.byteOffset, data.byteLength)
  let raw = ''
  for (const b of bytes) raw += String.fromCharCode(b)
  return btoa(raw).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** Passkeys need a secure page (https://, or http://localhost while developing) and a browser that has them. */
export function passkeysWork(): boolean {
  return typeof window !== 'undefined' && window.isSecureContext && 'PublicKeyCredential' in window && !!navigator.credentials?.create
}

const ids = (list: Json[] | undefined): PublicKeyCredentialDescriptor[] =>
  (list ?? []).map((c) => ({ type: 'public-key', id: toBytes(c.id), ...(c.transports ? { transports: c.transports } : {}) }))

function answer(cred: PublicKeyCredential): Json {
  const r = cred.response
  const response: Json = { clientDataJSON: toText(r.clientDataJSON) }
  if (r instanceof AuthenticatorAttestationResponse) {
    response.attestationObject = toText(r.attestationObject)
    response.transports = r.getTransports?.() ?? []
  } else {
    const a = r as AuthenticatorAssertionResponse
    response.authenticatorData = toText(a.authenticatorData)
    response.signature = toText(a.signature)
    if (a.userHandle) response.userHandle = toText(a.userHandle)
  }
  const out: Json = { id: cred.id, rawId: toText(cred.rawId), type: cred.type, response, clientExtensionResults: cred.getClientExtensionResults() }
  if (cred.authenticatorAttachment) out.authenticatorAttachment = cred.authenticatorAttachment
  return out
}

/** Makes a passkey: the phone asks for Face ID, a fingerprint or the screen lock. */
export async function createPasskey(options: Json): Promise<Json> {
  const publicKey: PublicKeyCredentialCreationOptions = {
    ...(options as PublicKeyCredentialCreationOptions),
    challenge: toBytes(options.challenge),
    user: { ...options.user, id: toBytes(options.user.id) },
    excludeCredentials: ids(options.excludeCredentials),
  }
  const cred = await navigator.credentials.create({ publicKey })
  if (!cred) throw new DOMException('No passkey', 'NotAllowedError')
  return answer(cred as PublicKeyCredential)
}

/** Signs the server's challenge with a passkey the phone already holds for this site. */
export async function signWithPasskey(options: Json): Promise<Json> {
  const publicKey: PublicKeyCredentialRequestOptions = {
    ...(options as PublicKeyCredentialRequestOptions),
    challenge: toBytes(options.challenge),
    allowCredentials: ids(options.allowCredentials),
  }
  const cred = await navigator.credentials.get({ publicKey })
  if (!cred) throw new DOMException('No passkey', 'NotAllowedError')
  return answer(cred as PublicKeyCredential)
}

/** What went wrong with the browser's passkey prompt, in words the screen can show. */
export function passkeyTrouble(e: unknown): 'cancelled' | 'exists' | 'address' | null {
  if (!(e instanceof DOMException)) return null
  if (e.name === 'NotAllowedError' || e.name === 'AbortError') return 'cancelled' // closed, or timed out
  if (e.name === 'InvalidStateError') return 'exists'
  if (e.name === 'SecurityError') return 'address'
  return null
}
