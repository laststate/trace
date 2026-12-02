const env = import.meta.env
const backendURL = (env?.VITE_C15T_BACKEND_URL || '').trim()
const sentryDSN = (env?.VITE_SENTRY_DSN || '').trim()

export const consentEnabled = Boolean(backendURL) || Boolean(env?.DEV)
export const sentryEnabled = consentEnabled && Boolean(sentryDSN)
