<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD N a month, to USD N for MONTH. No infrastructure limit is set, so this estimate asks nothing of you.**

### Costroid

4 parts are left out of the estimate.

Kubernetes, `cache`: the change asks the cluster for 0.1 vCPU and 128 MiB more, room worth USD N to USD N a month.

Kubernetes, `db`: the change asks the cluster for 0.1 vCPU and 128 MiB less, room worth USD N to USD N a month. Its command prints nothing after the change. If it only moved to another file, correct its line in DEPLOYMENTS and this figure goes away.

Kubernetes, `ingress`: the change asks the cluster for 0.2 vCPU and 180 MiB more, room worth USD N to USD N a month.

Kubernetes, `production`: the change asks the cluster for 0.5 vCPU and 1 GiB more, room worth USD N to USD N a month.

Kubernetes: the change does not move what the pods of `metrics` ask for.

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD N a month. 4 cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each. Rows by quality: complete 4, defaulted_attribute 1.

| Project | Resource | Part | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `cache` | `PersistentVolumeClaim shop/redis-data-cache-redis-replicas-1` | `storage` | `AmazonEC2` | MONTH | USD N | +USD N | Estimated |
| `ingress` | `Service ingress/ingress-ingress-nginx-controller` | `hours` | `AWSELB` | MONTH | USD N | USD N | Estimated |
| `db` | `PersistentVolumeClaim shop/data-db-postgresql-0` | `storage` | `AmazonEC2` | MONTH | USD N | USD N | Estimated |
| `cache` | `PersistentVolumeClaim shop/redis-data-cache-redis-master-0` | `storage` | `AmazonEC2` | MONTH | USD N | USD N | Estimated |
| `cache` | `PersistentVolumeClaim shop/redis-data-cache-redis-replicas-0` | `storage` | `AmazonEC2` | MONTH | USD N | USD N | Estimated |

Left out until the usage file states their quantities:

- In `ingress`, `Service ingress/ingress-ingress-nginx-controller`, data processed: `data_processed_gb`, at USD N per `GB`.
- In `ingress`, `Service ingress/ingress-ingress-nginx-controller`, public ipv4 addresses: `public_ipv4_addresses`, at USD N per `Hours`.
- In `ingress`, `Service ingress/ingress-ingress-nginx-controller`, internet egress: `internet_egress_gb`, at USD N per `GB`.

`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.

</details>

<details>
<summary>What the pods ask for</summary>

**`cache`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `shop/cache-redis-replicas` | 1, then 2 | 0.1 vCPU, 128 MiB | 0.1 vCPU, 128 MiB | 0.1 vCPU, 128 MiB | 0.2 vCPU, 256 MiB |

The change also asks for 8 GiB more of volumes. The estimate prices them.

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

**`db`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| StatefulSet `shop/db-postgresql` | 1, then none | 0.1 vCPU, 128 MiB | none | 0.1 vCPU, 128 MiB | none |

`shop/db-postgresql` loses pods and keeps their volumes, which are billed until someone deletes their claims.

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

**`ingress`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `ingress/ingress-ingress-nginx-controller` | 1, then 3 | 0.1 vCPU, 90 MiB | 0.1 vCPU, 90 MiB | 0.1 vCPU, 90 MiB | 0.3 vCPU, 270 MiB |

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

**`production`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `shop/shop` | 4, then 6 | 0.25 vCPU, 512 MiB | 0.25 vCPU, 512 MiB | 1 vCPU, 2 GiB | 1.5 vCPU, 3 GiB |

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing.

</details>

This is one run, not a total across runs.

