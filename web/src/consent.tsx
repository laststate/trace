import type { ReactNode } from 'react'
import { sentry } from '@c15t/integrations/sentry'
import { umamiAnalytics } from '@c15t/integrations/umami-analytics'
import { vercelSpeedInsights } from '@c15t/integrations/vercel-speed-insights'
import {
  ConsentBanner,
  ConsentDialog,
  ConsentDialogLink,
  ConsentProvider,
  hosted,
  local,
} from 'c15t/react'
import { getClient, init, setUser } from '@sentry/react'
import { consentEnabled } from './consent-config'

const backendURL = (import.meta.env.VITE_C15T_BACKEND_URL || '').trim()
const sentryDSN = (import.meta.env.VITE_SENTRY_DSN || '').trim()
const umamiWebsiteId = (import.meta.env.VITE_UMAMI_WEBSITE_ID || '').trim()
const umamiScriptURL = (import.meta.env.VITE_UMAMI_SCRIPT_URL || '').trim()
const umamiHostURL = (import.meta.env.VITE_UMAMI_HOST_URL || '').trim()

const mode = backendURL
  ? hosted({ backendURL })
  : local({ acknowledgeNoRecords: true })

// c15t owns every optional script. Sentry uses our SDK but is initialised only
// while `measurement` is allowed (`after-consent`), so self-hosted installs
// with no DSN send nothing and need no banner.
const scripts = [
  ...(sentryDSN
    ? [
        sentry({
          getClient,
          init,
          setUser,
          initOptions: {
            dsn: sentryDSN,
            tracesSampleRate: 0.1,
            maxBreadcrumbs: 0,
            release: `trace-web@${import.meta.env.VITE_SITE_URL || 'self-hosted'}`,
            beforeSend(event: any) {
              delete event.user
              delete event.request
              return event
            },
          },
          loadMode: 'after-consent',
        }),
      ]
    : []),
  ...(umamiWebsiteId
    ? [
        umamiAnalytics({
          websiteId: umamiWebsiteId,
          ...(umamiScriptURL ? { scriptUrl: umamiScriptURL } : {}),
          ...(umamiHostURL ? { hostUrl: umamiHostURL } : {}),
        }),
      ]
    : []),
  ...(import.meta.env.PROD ? [vercelSpeedInsights()] : []),
]

export function PrivacySettingsLink({ className }: { className?: string }) {
  if (!consentEnabled) return null
  return <ConsentDialogLink className={className}>Privacy settings</ConsentDialogLink>
}

export function Consent({ children }: { children: ReactNode }) {
  if (!consentEnabled) return <>{children}</>
  return (
    <ConsentProvider options={{ mode, scripts, colorScheme: 'dark' }}>
      {children}
      <ConsentBanner />
      <ConsentDialog />
    </ConsentProvider>
  )
}
