import type { AwsResource } from '@/types/aws'

const TYPE_LABELS: Record<string, string> = {
  vpc:              'VPC',
  subnet:           'Subnet',
  internet_gateway: 'IGW',
  nat_gateway:      'NAT',
  network_acl:      'NACL',
  route_table:      'RT',
  security_group:   'SG',
  ec2:              'EC2',
  alb:              'ALB',
  rds:              'RDS',
}

const TYPE_COLORS: Record<string, { bg: string; border: string; label: string }> = {
  vpc:              { bg: 'rgba(30,58,138,0.35)',  border: '#3b82f6', label: '#93c5fd' },
  subnet:           { bg: 'rgba(30,58,138,0.2)',   border: '#2563eb', label: '#60a5fa' },
  internet_gateway: { bg: 'rgba(88,28,135,0.35)',  border: '#a855f7', label: '#d8b4fe' },
  nat_gateway:      { bg: 'rgba(6,78,59,0.35)',    border: '#10b981', label: '#6ee7b7' },
  network_acl:      { bg: 'rgba(12,74,110,0.35)',  border: '#0ea5e9', label: '#7dd3fc' },
  route_table:      { bg: 'rgba(55,48,163,0.35)',  border: '#6366f1', label: '#a5b4fc' },
  security_group:   { bg: 'rgba(113,63,18,0.35)',  border: '#d97706', label: '#fbbf24' },
  ec2:              { bg: 'rgba(20,83,45,0.35)',   border: '#22c55e', label: '#86efac' },
  alb:              { bg: 'rgba(124,45,18,0.35)',  border: '#f97316', label: '#fdba74' },
  rds:              { bg: 'rgba(127,29,29,0.35)',  border: '#ef4444', label: '#fca5a5' },
}

const FALLBACK = { bg: 'rgba(31,41,55,0.5)', border: '#4b5563', label: '#9ca3af' }

const CONTAINER_TYPES = new Set<string>(['vpc'])
const SUB_CONTAINER_TYPES = new Set<string>(['subnet'])

interface ResourceCardProps {
  resource: AwsResource
  selected: boolean
  onClick: (resource: AwsResource) => void
  children?: React.ReactNode
}

export default function ResourceCard({ resource, selected, onClick, children }: ResourceCardProps) {
  const c = TYPE_COLORS[resource.type] ?? FALLBACK
  const isContainer    = CONTAINER_TYPES.has(resource.type)
  const isSubContainer = SUB_CONTAINER_TYPES.has(resource.type)

  const sizeStyle: React.CSSProperties = isContainer
    ? { width: '100%', boxSizing: 'border-box' }
    : isSubContainer
      ? { flex: '1 1 200px', minWidth: '200px' }
      : { minWidth: '160px' }

  const padding = isContainer
    ? '14px 20px 20px'
    : children ? '10px 12px 12px' : '8px 12px'

  return (
    <div
      data-resource-id={resource.id}
      onClick={e => { e.stopPropagation(); onClick(resource) }}
      style={{
        ...sizeStyle,
        background: c.bg,
        border: `${isContainer ? '2px' : '1px'} solid ${selected ? '#ffffff' : c.border}`,
        borderRadius: isContainer ? '8px' : '6px',
        padding,
        cursor: 'pointer',
        boxShadow: selected
          ? `0 0 0 2px #ffffff44, 0 0 16px ${c.border}66`
          : isContainer
            ? `0 0 24px ${c.border}33, inset 0 0 40px ${c.border}08`
            : `0 0 8px ${c.border}22`,
        transition: 'box-shadow 0.2s, border-color 0.2s',
      }}
    >
      <div style={{ marginBottom: children ? '12px' : 0 }}>
        <div style={{
          fontSize: '9px',
          letterSpacing: '0.15em',
          textTransform: 'uppercase',
          color: c.label,
          fontFamily: 'monospace',
          marginBottom: '2px',
        }}>
          {TYPE_LABELS[resource.type] ?? resource.type}
        </div>
        <div style={{
          fontSize: isContainer ? '12px' : '11px',
          color: '#e5e7eb',
          fontWeight: isContainer ? 600 : 500,
          fontFamily: 'monospace',
          maxWidth: isContainer ? '100%' : '220px',
          overflow: 'hidden',
          textOverflow: 'ellipsis',
          whiteSpace: 'nowrap',
        }}>
          {resource.name}
        </div>
      </div>

      {children && (
        <div style={{
          display: 'flex',
          flexWrap: 'wrap',
          gap: isContainer ? '12px' : '8px',
          minHeight: isContainer ? '80px' : undefined,
          alignItems: 'flex-start',
        }}>
          {children}
        </div>
      )}
    </div>
  )
}
