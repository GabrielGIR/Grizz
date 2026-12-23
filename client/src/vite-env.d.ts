/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Where the API is, if not on the app's own origin. */
  readonly VITE_API_URL?: string
  /** With a domain, people sign in through Auth0; without it, with the local API's tokens. */
  readonly VITE_AUTH0_DOMAIN?: string
  readonly VITE_AUTH0_CLIENT_ID?: string
  readonly VITE_AUTH0_AUDIENCE?: string
  /** Where the owner writes to pay for a plan: an email or a phone. */
  readonly VITE_CONTACTO?: string
}
