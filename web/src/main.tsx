import React from 'react'
import ReactDOM from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App'
import { consentEnabled } from './consent-config'
import { ErrorBoundary } from './ErrorBoundary'
import './tokens.css'
import './styles.css'
import './skin.css'

// OIDC / legacy hash token
if (location.hash.startsWith('#token=')) {
  const t = decodeURIComponent(location.hash.slice(7).split('&')[0])
  localStorage.setItem('trace_session', t)
  history.replaceState(null, '', location.pathname + location.search)
}

// Migrate old hash routes → path routes once
if (location.hash.startsWith('#/')) {
  const path = location.hash.slice(1)
  history.replaceState(null, '', path)
}

const rootElement = document.getElementById('root')
if (!rootElement) throw new Error('Missing app root element')

const root = ReactDOM.createRoot(rootElement)

/** Keep ErrorBoundary outermost so a failing consent provider is recoverable. */
function render(content: React.ReactNode) {
  root.render(
    <React.StrictMode>
      <ErrorBoundary>{content}</ErrorBoundary>
    </React.StrictMode>,
  )
}

function renderApp(ConsentGate?: React.ComponentType<{ children: React.ReactNode }>) {
  const app = (
    <BrowserRouter>
      <App />
    </BrowserRouter>
  )
  render(ConsentGate ? <ConsentGate>{app}</ConsentGate> : app)
}

if (consentEnabled) {
  render(<div className="panel" role="status">Loading privacy controls…</div>)
  void import('./consent')
    .then(({ Consent }) => renderApp(Consent))
    .catch((error: unknown) => {
      console.error('Failed to load privacy controls', error)
      render(
        <div className="panel error-boundary" role="alert">
          <h2>Privacy controls could not be loaded</h2>
          <p className="meta">Reload the page to try again.</p>
          <button type="button" className="btn" onClick={() => location.reload()}>Reload</button>
        </div>,
      )
    })
} else {
  renderApp()
}
