// Base64url <-> ArrayBuffer helpers for the WebAuthn binary fields.

export function base64urlToBuffer(base64url) {
  const padded = base64url.replace(/-/g, '+').replace(/_/g, '/')
    .padEnd(Math.ceil(base64url.length / 4) * 4, '=')
  const binary = atob(padded)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes.buffer
}

export function bufferToBase64url(buffer) {
  const bytes = new Uint8Array(buffer)
  let binary = ''
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

// Convert server creation options (base64url strings) into the binary shape
// navigator.credentials.create() expects.
export function decodeCreationOptions(options) {
  const publicKey = { ...options.publicKey }
  publicKey.challenge = base64urlToBuffer(publicKey.challenge)
  publicKey.user = { ...publicKey.user, id: base64urlToBuffer(publicKey.user.id) }
  if (publicKey.excludeCredentials) {
    publicKey.excludeCredentials = publicKey.excludeCredentials.map((c) => ({
      ...c, id: base64urlToBuffer(c.id),
    }))
  }
  return publicKey
}

// Convert server request options into the shape navigator.credentials.get() expects.
export function decodeRequestOptions(options) {
  const publicKey = { ...options.publicKey }
  publicKey.challenge = base64urlToBuffer(publicKey.challenge)
  if (publicKey.allowCredentials) {
    publicKey.allowCredentials = publicKey.allowCredentials.map((c) => ({
      ...c, id: base64urlToBuffer(c.id),
    }))
  }
  return publicKey
}

// Serialize a PublicKeyCredential (create or get) into the JSON the server parses.
export function encodeCredential(cred) {
  const response = {}
  const r = cred.response
  if (r.attestationObject) {
    response.attestationObject = bufferToBase64url(r.attestationObject)
    response.clientDataJSON = bufferToBase64url(r.clientDataJSON)
    // go-webauthn reads response.transports during registration to store how
    // the authenticator can be reached (internal, hybrid, usb, ...).
    if (r.getTransports) response.transports = r.getTransports()
  } else {
    response.authenticatorData = bufferToBase64url(r.authenticatorData)
    response.clientDataJSON = bufferToBase64url(r.clientDataJSON)
    response.signature = bufferToBase64url(r.signature)
    response.userHandle = r.userHandle ? bufferToBase64url(r.userHandle) : null
  }
  return {
    id: cred.id,
    rawId: bufferToBase64url(cred.rawId),
    type: cred.type,
    clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {},
    response,
  }
}
