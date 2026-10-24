import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

// Mock the passkeys composable so we never touch real WebAuthn APIs.
vi.mock('../composables/usePasskeys', () => ({
  loginWithPasskey: vi.fn(),
  conditionalUiAvailable: vi.fn(() => Promise.resolve(false)),
}))

// Mock the API service so form submissions and auth calls are controllable.
vi.mock('../services/api', () => ({
  loginUser: vi.fn(),
  registerUser: vi.fn(),
}))

// Mock the auth store so login() is a no-op spy.
vi.mock('../stores/auth', () => ({
  useAuth: () => ({ login: vi.fn() }),
}))

import LoginForm from './LoginForm.vue'
import * as passkeys from '../composables/usePasskeys'

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

const mountForm = () =>
  mount(LoginForm, {
    attachTo: document.body,
  })

const passkeyButton = (wrapper) =>
  wrapper.find('button.passkey-button')

// ---------------------------------------------------------------------------
// Test suites
// ---------------------------------------------------------------------------

describe('LoginForm passkey button visibility', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.clearAllMocks()
  })

  it('does NOT render the passkey button when window.PublicKeyCredential is undefined', () => {
    // jsdom does not define PublicKeyCredential by default; ensure it's absent.
    vi.stubGlobal('PublicKeyCredential', undefined)
    const wrapper = mountForm()
    expect(passkeyButton(wrapper).exists()).toBe(false)
  })

  it('renders the passkey button in login mode when PublicKeyCredential is stubbed', () => {
    vi.stubGlobal('PublicKeyCredential', class {})
    const wrapper = mountForm()
    expect(passkeyButton(wrapper).exists()).toBe(true)
  })

  it('hides the passkey button in register mode', async () => {
    vi.stubGlobal('PublicKeyCredential', class {})
    const wrapper = mountForm()
    // Toggle to register mode.
    await wrapper.find('button.switch-button').trigger('click')
    expect(passkeyButton(wrapper).exists()).toBe(false)
  })
})

describe('LoginForm passkey button click handler', () => {
  beforeEach(() => {
    vi.stubGlobal('PublicKeyCredential', class {})
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('calls loginWithPasskey with conditional: false on click', async () => {
    passkeys.loginWithPasskey.mockResolvedValue(null)
    const wrapper = mountForm()
    await passkeyButton(wrapper).trigger('click')
    await flushPromises()
    expect(passkeys.loginWithPasskey).toHaveBeenCalledWith({ conditional: false })
  })

  it('emits login-success with the token and user on a successful passkey login', async () => {
    const fakeResult = { token: 'tok-abc', user: { id: 'u1', email: 'a@b.c' } }
    passkeys.loginWithPasskey.mockResolvedValue(fakeResult)

    const wrapper = mountForm()
    await passkeyButton(wrapper).trigger('click')
    await flushPromises()

    const emitted = wrapper.emitted('login-success')
    expect(emitted).toHaveLength(1)
    expect(emitted[0][0]).toMatchObject({ token: 'tok-abc', user: { id: 'u1', email: 'a@b.c' } })
  })

  it('shows an error message when loginWithPasskey rejects with a generic error', async () => {
    passkeys.loginWithPasskey.mockRejectedValue(new Error('Server error'))
    const wrapper = mountForm()
    await passkeyButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.find('.error-message').exists()).toBe(true)
    expect(wrapper.find('.error-message').text()).toContain('Passkey sign-in failed')
  })

  it('does NOT show an error when user cancels the dialog (NotAllowedError)', async () => {
    const err = new DOMException('User cancelled', 'NotAllowedError')
    passkeys.loginWithPasskey.mockRejectedValue(err)
    const wrapper = mountForm()
    await passkeyButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.find('.error-message').exists()).toBe(false)
  })

  it('does NOT show an error when the request is aborted (AbortError)', async () => {
    const err = new DOMException('Aborted', 'AbortError')
    passkeys.loginWithPasskey.mockRejectedValue(err)
    const wrapper = mountForm()
    await passkeyButton(wrapper).trigger('click')
    await flushPromises()

    expect(wrapper.find('.error-message').exists()).toBe(false)
  })
})
