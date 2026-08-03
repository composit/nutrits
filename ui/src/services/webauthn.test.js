import { describe, it, expect } from 'vitest'
import {
  base64urlToBuffer,
  bufferToBase64url,
  decodeCreationOptions,
  encodeCredential,
} from './webauthn'

describe('base64url helpers', () => {
  it('round-trips bytes', () => {
    const original = new Uint8Array([0, 1, 2, 250, 251, 252, 253, 254, 255])
    const encoded = bufferToBase64url(original.buffer)
    expect(encoded).not.toMatch(/[+/=]/) // url-safe, unpadded
    const decoded = new Uint8Array(base64urlToBuffer(encoded))
    expect(Array.from(decoded)).toEqual(Array.from(original))
  })

  it('decodes a known base64url value', () => {
    const decoded = new Uint8Array(base64urlToBuffer('aGVsbG8'))
    expect(new TextDecoder().decode(decoded)).toBe('hello')
  })
})

describe('decodeCreationOptions', () => {
  it('converts challenge and user.id to ArrayBuffers', () => {
    const options = {
      publicKey: {
        challenge: 'aGVsbG8', // "hello"
        user: {
          id: 'aGVsbG8',
          name: 'test@example.com',
          displayName: 'Test User',
        },
        rp: { name: 'Test RP', id: 'example.com' },
        pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
        timeout: 60000,
      },
    }

    const result = decodeCreationOptions(options)

    expect(result.challenge).toBeInstanceOf(ArrayBuffer)
    expect(result.user.id).toBeInstanceOf(ArrayBuffer)
    expect(new TextDecoder().decode(result.challenge)).toBe('hello')
    expect(new TextDecoder().decode(result.user.id)).toBe('hello')
  })

  it('preserves other fields unchanged', () => {
    const options = {
      publicKey: {
        challenge: 'aGVsbG8',
        user: {
          id: 'aGVsbG8',
          name: 'test@example.com',
          displayName: 'Test User',
        },
        rp: { name: 'Test RP', id: 'example.com' },
        pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
        timeout: 60000,
      },
    }

    const result = decodeCreationOptions(options)

    expect(result.rp).toEqual({ name: 'Test RP', id: 'example.com' })
    expect(result.pubKeyCredParams).toEqual([{ type: 'public-key', alg: -7 }])
    expect(result.timeout).toBe(60000)
    expect(result.user.name).toBe('test@example.com')
    expect(result.user.displayName).toBe('Test User')
  })

  it('converts excludeCredentials ids to ArrayBuffers', () => {
    const options = {
      publicKey: {
        challenge: 'aGVsbG8',
        user: { id: 'aGVsbG8', name: 'test@example.com', displayName: 'Test' },
        excludeCredentials: [
          { type: 'public-key', id: 'aGVsbG8', transports: ['usb'] },
        ],
      },
    }

    const result = decodeCreationOptions(options)

    expect(result.excludeCredentials[0].id).toBeInstanceOf(ArrayBuffer)
    expect(result.excludeCredentials[0].type).toBe('public-key')
    expect(result.excludeCredentials[0].transports).toEqual(['usb'])
  })
})

describe('encodeCredential (assertion shape)', () => {
  it('encodes assertion response fields to base64url strings', () => {
    const helloBytes = new TextEncoder().encode('hello')
    const worldBytes = new TextEncoder().encode('world')
    const sigBytes = new TextEncoder().encode('signature')
    const handleBytes = new TextEncoder().encode('handle')

    const cred = {
      id: 'cred-id-string',
      rawId: helloBytes.buffer,
      type: 'public-key',
      getClientExtensionResults: () => ({ appid: true }),
      response: {
        // No attestationObject → assertion path
        authenticatorData: helloBytes.buffer,
        clientDataJSON: worldBytes.buffer,
        signature: sigBytes.buffer,
        userHandle: handleBytes.buffer,
      },
    }

    const encoded = encodeCredential(cred)

    expect(encoded.id).toBe('cred-id-string')
    expect(encoded.type).toBe('public-key')
    expect(encoded.rawId).toBe(bufferToBase64url(helloBytes.buffer))
    expect(encoded.clientExtensionResults).toEqual({ appid: true })

    expect(typeof encoded.response.authenticatorData).toBe('string')
    expect(typeof encoded.response.clientDataJSON).toBe('string')
    expect(typeof encoded.response.signature).toBe('string')
    expect(typeof encoded.response.userHandle).toBe('string')

    // Verify round-trip correctness
    expect(new TextDecoder().decode(base64urlToBuffer(encoded.response.authenticatorData))).toBe('hello')
    expect(new TextDecoder().decode(base64urlToBuffer(encoded.response.clientDataJSON))).toBe('world')
    expect(new TextDecoder().decode(base64urlToBuffer(encoded.response.signature))).toBe('signature')
    expect(new TextDecoder().decode(base64urlToBuffer(encoded.response.userHandle))).toBe('handle')

    // attestationObject must NOT be present in assertion
    expect(encoded.response.attestationObject).toBeUndefined()
  })

  it('sets userHandle to null when absent', () => {
    const bytes = new TextEncoder().encode('data')

    const cred = {
      id: 'cred-id',
      rawId: bytes.buffer,
      type: 'public-key',
      getClientExtensionResults: () => ({}),
      response: {
        authenticatorData: bytes.buffer,
        clientDataJSON: bytes.buffer,
        signature: bytes.buffer,
        userHandle: null,
      },
    }

    const encoded = encodeCredential(cred)
    expect(encoded.response.userHandle).toBeNull()
  })
})

describe('encodeCredential (attestation shape)', () => {
  it('includes transports when the attestation response supports getTransports', () => {
    const bytes = new TextEncoder().encode('data')

    const cred = {
      id: 'cred-id',
      rawId: bytes.buffer,
      type: 'public-key',
      getClientExtensionResults: () => ({}),
      response: {
        attestationObject: bytes.buffer,
        clientDataJSON: bytes.buffer,
        getTransports: () => ['internal', 'hybrid'],
      },
    }

    const encoded = encodeCredential(cred)
    expect(typeof encoded.response.attestationObject).toBe('string')
    expect(encoded.response.transports).toEqual(['internal', 'hybrid'])
  })

  it('omits transports when getTransports is unavailable', () => {
    const bytes = new TextEncoder().encode('data')

    const cred = {
      id: 'cred-id',
      rawId: bytes.buffer,
      type: 'public-key',
      getClientExtensionResults: () => ({}),
      response: {
        attestationObject: bytes.buffer,
        clientDataJSON: bytes.buffer,
      },
    }

    const encoded = encodeCredential(cred)
    expect('transports' in encoded.response).toBe(false)
  })
})
