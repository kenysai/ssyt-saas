// WebAuthn ArrayBuffer <-> base64url conversion utilities.
// The WebAuthn browser API works with ArrayBuffers, but our backend exchanges base64url strings.

export function bufferToBase64url(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf)
  let str = ''
  for (const byte of bytes) str += String.fromCharCode(byte)
  return btoa(str).replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, '')
}

export function base64urlToBuffer(s: string): ArrayBuffer {
  const padded = s + '='.repeat((4 - (s.length % 4)) % 4)
  const binary = atob(padded.replace(/-/g, '+').replace(/_/g, '/'))
  const buf = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) buf[i] = binary.charCodeAt(i)
  return buf.buffer
}

// Converts backend-issued creation options (base64url strings) to the format
// expected by navigator.credentials.create().
export function prepareCreationOptions(opts: Record<string, unknown>): CredentialCreationOptions {
  const pubKey = opts.publicKey as Record<string, unknown>
  return {
    publicKey: {
      ...pubKey,
      challenge: base64urlToBuffer(pubKey.challenge as string),
      user: {
        ...(pubKey.user as object),
        id: base64urlToBuffer((pubKey.user as Record<string, string>).id),
      },
      excludeCredentials: ((pubKey.excludeCredentials as Array<Record<string, string>>) ?? []).map((c) => ({
        ...c,
        id: base64urlToBuffer(c.id),
      })),
    } as PublicKeyCredentialCreationOptions,
  }
}

// Converts backend-issued request options (base64url strings) to the format
// expected by navigator.credentials.get().
export function prepareRequestOptions(opts: Record<string, unknown>): CredentialRequestOptions {
  const pubKey = opts.publicKey as Record<string, unknown>
  return {
    publicKey: {
      ...pubKey,
      challenge: base64urlToBuffer(pubKey.challenge as string),
      allowCredentials: ((pubKey.allowCredentials as Array<Record<string, string>>) ?? []).map((c) => ({
        ...c,
        id: base64urlToBuffer(c.id),
      })),
    } as PublicKeyCredentialRequestOptions,
  }
}

// Serializes a PublicKeyCredential from navigator.credentials.create() to a
// JSON-safe object (base64url-encodes all ArrayBuffer fields).
export function serializeCredential(cred: PublicKeyCredential): unknown {
  const resp = cred.response as AuthenticatorAttestationResponse
  return {
    id: cred.id,
    rawId: bufferToBase64url(cred.rawId),
    type: cred.type,
    response: {
      clientDataJSON: bufferToBase64url(resp.clientDataJSON),
      attestationObject: bufferToBase64url(resp.attestationObject),
    },
  }
}

// Serializes a PublicKeyCredential from navigator.credentials.get() to a
// JSON-safe object (base64url-encodes all ArrayBuffer fields).
export function serializeAssertion(cred: PublicKeyCredential): unknown {
  const resp = cred.response as AuthenticatorAssertionResponse
  return {
    id: cred.id,
    rawId: bufferToBase64url(cred.rawId),
    type: cred.type,
    response: {
      clientDataJSON: bufferToBase64url(resp.clientDataJSON),
      authenticatorData: bufferToBase64url(resp.authenticatorData),
      signature: bufferToBase64url(resp.signature),
      userHandle: resp.userHandle ? bufferToBase64url(resp.userHandle) : null,
    },
  }
}
