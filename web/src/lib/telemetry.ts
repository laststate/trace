/** Single coupling point to error telemetry. Never import product/Lep data here. */
import { sentryEnabled } from '../consent-config'

const SENSITIVE_KEYS = new Set([
  'authorization', 'cookie', 'setcookie', 'token', 'accesstoken', 'refreshtoken',
  'password', 'secret', 'apikey', 'deviceid', 'fingerprint', 'firmwareversion',
  'payload', 'lep', 'email',
])

function redact(value: unknown): unknown {
  if (typeof value === 'string') {
    // Keep paths, drop query strings and fragments (they can carry tokens).
    return value.replace(/([?#]).*$/, '')
  }
  if (Array.isArray(value)) return value.map(redact)
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const [key, v] of Object.entries(value)) {
      if (SENSITIVE_KEYS.has(key.toLowerCase().replace(/[_-]/g, ''))) continue
      out[key] = redact(v)
    }
    return out
  }
  return value
}

/** Remove device identifiers, credentials and URL query data before any export. */
export function scrubContext<T>(context: T): T {
  return redact(context) as T
}

/** Sentry hint carrying only scrubbed context. */
export function buildHint(context?: Record<string, unknown>) {
  return context ? { contexts: { trace: scrubContext(context) } } : undefined
}

/** No-op until c15t initialises the Sentry client after consent. */
export function reportError(error: unknown, context?: Record<string, unknown>) {
  if (!sentryEnabled) return

  // Sentry's CaptureContext is a union of Scope/EventHint shapes; our scrubbed
  // object is a plain record and is safe at this boundary.
  void import('@sentry/react')
    .then(({ captureException, getClient }) => {
      if (!getClient()) return
      captureException(error, buildHint(context) as any)
    })
    .catch((loadError: unknown) => {
      console.error('Failed to load Sentry for error reporting', loadError)
    })
}
