variable "site_name" {
  description = "Name of an existing site in Nexus Dashboard Orchestration."
  type        = string
}

variable "routed_interface" {
  description = "Optional routed interface on an available physical port in the selected site, with static routes on the node and BGP peers on the interface. Use a pod/node key such as 1/101 and a path such as eth1/2."
  type = object({
    node_key     = string
    path         = string
    router_id    = string
    ipv4_address = string
    ipv6_address = optional(string)
    mac          = string
    secondary_ips = optional(map(object({
      dhcp_relay   = optional(bool)
      nd_ra_prefix = optional(bool)
      ipv6_dad     = optional(bool)
    })))
    static_routes = optional(map(object({
      description   = optional(string)
      next_hop_null = optional(bool)
      next_hops = optional(map(object({
        administrative_distance = optional(number)
      })))
    })))
    bgp_peers = optional(map(object({
      description = optional(string)
      remote_asn  = optional(number)
    })))
  })
  default = null
}

variable "bgp_peer_passwords" {
  description = "Optional BGP authentication passwords indexed by the exact peer map key in the routed interface."
  type        = map(string)
  default     = {}
  sensitive   = true
}

variable "node_group_bfd_key" {
  description = "Multi-hop BFD authentication key for the edge node group."
  type        = string
  sensitive   = true
}
