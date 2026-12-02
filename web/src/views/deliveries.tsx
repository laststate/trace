// Delivery log — did the alert actually reach the chat?
import React, { useEffect, useState } from 'react'
import { api } from '../api'

interface Delivery {
  id: string
  channel: string
  target: string
  success: boolean
  status_code: number
  attempts: number
  error?: string
  created_at: string
}

export default function DeliveriesView() {
  const [items, setItems] = useState<Delivery[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let stopped = false
    async function load() {
      try {
        const data = await api('/api/deliveries?limit=100')
        if (!stopped) setItems(data.items || [])
      } catch (e: any) {
        if (!stopped) setError(e?.message || 'Could not load delivery log')
      }
    }
    load()
    return () => { stopped = true }
  }, [])

  return (
    <div className="view" data-testid="deliveries">
      <div className="panel-head"><h2>Delivery log</h2></div>
      {error && <div className="panel error" role="alert">{error}</div>}
      {!items ? <div className="empty">Loading…</div> : items.length === 0 ? (
        <div className="panel empty">No recorded deliveries</div>
      ) : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Channel</th><th>Target</th><th>OK</th><th>Status</th><th>Attempts</th><th>Error</th><th>When</th></tr></thead>
            <tbody>
              {items.map(d => (
                <tr key={d.id}>
                  <td>{d.channel}</td>
                  <td className="mono">{d.target}</td>
                  <td>{d.success ? 'yes' : 'no'}</td>
                  <td>{d.status_code || '—'}</td>
                  <td>{d.attempts}</td>
                  <td>{d.error || ''}</td>
                  <td>{new Date(d.created_at).toLocaleString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
