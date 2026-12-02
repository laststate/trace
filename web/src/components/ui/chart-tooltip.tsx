import { useState, type ReactNode } from 'react'

interface ChartTooltipProps {
  children: ReactNode
  content: { x: string; y: number; label?: string }[]
  getValueLabel?: (value: number) => string
}

/** Optional wrapper for charts that want a DOM tooltip. Charts own their own tooltip by default. */
export function ChartTooltip({ children, content, getValueLabel }: ChartTooltipProps) {
  const [hovered, setHovered] = useState(false)
  const format = (value: number) => (getValueLabel ? getValueLabel(value) : value.toLocaleString())

  return (
    <div className="ls-tooltip-anchor" onMouseEnter={() => setHovered(true)} onMouseLeave={() => setHovered(false)}>
      {children}
      {hovered && content.length > 0 && (
        <div className="ls-tooltip" role="tooltip">
          <div className="ls-tooltip-label">{content[0].x}</div>
          {content.map((item, i) => (
            <div className="ls-row" key={i}>
              <i className={`ls-swatch ls-swatch-${(i % 5) + 1}`} />
              <span>{item.label || 'value'}</span>
              <strong>{format(item.y)}</strong>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
