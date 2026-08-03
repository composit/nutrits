import {
  passkeyLoginBegin,
  passkeyLoginFinish,
  passkeyRegisterBegin,
  passkeyRegisterFinish,
} from '../services/api'
import { decodeCreationOptions, decodeRequestOptions, encodeCredential } from '../services/webauthn'

// Starts a usernameless login. Pass an AbortSignal for conditional (autofill) UI.
// Returns the auth payload ({ token, user }) or null if no credential was selected.
export async function loginWithPasskey({ signal, conditional = false } = {}) {
  const { data: begin } = await passkeyLoginBegin()
  const publicKey = decodeRequestOptions(begin.options)
  const assertion = await navigator.credentials.get({
    publicKey,
    signal,
    mediation: conditional ? 'conditional' : 'optional',
  })
  if (!assertion) return null
  const { data } = await passkeyLoginFinish(begin.session_id, encodeCredential(assertion))
  return data
}

// Enrolls a passkey for the logged-in user.
export async function enrollPasskey(name) {
  const { data: begin } = await passkeyRegisterBegin()
  const publicKey = decodeCreationOptions(begin.options)
  const cred = await navigator.credentials.create({ publicKey })
  const { data } = await passkeyRegisterFinish(begin.session_id, name || '', encodeCredential(cred))
  return data
}

// True when the browser supports conditional-UI (autofill) passkeys.
export async function conditionalUiAvailable() {
  return !!(
    window.PublicKeyCredential &&
    window.PublicKeyCredential.isConditionalMediationAvailable &&
    (await window.PublicKeyCredential.isConditionalMediationAvailable())
  )
}
