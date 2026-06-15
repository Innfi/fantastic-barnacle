export type ResourceType =
  | 'vpc' | 'subnet'
  | 'internet_gateway' | 'nat_gateway' | 'network_acl' | 'route_table'
  | 'security_group'
  | 'ec2' | 'alb' | 'rds'

export interface AwsResource {
  id: string
  type: ResourceType
  name: string
  region: string
  // basis = networking layer (vpc, subnet, igw, sg)
  // compute = top layer (ec2, alb, rds)
  layer: 'basis' | 'compute'
  parentId?: string  // e.g. subnet id for ec2
  metadata: Record<string, string>
}

export interface AwsTopology {
  resources: AwsResource[]
  region: string
  fetchedAt: string
}
