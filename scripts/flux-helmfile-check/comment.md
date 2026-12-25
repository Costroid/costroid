<!-- costroid:comment -->
**Infrastructure, estimated: the change adds USD N a month, to USD N for MONTH. No infrastructure limit is set, so this estimate asks nothing of you.**

### Costroid

4 parts are left out of the estimate.

Kubernetes, `europe`: the change asks the cluster for 0.5 vCPU and 512 MiB more, room worth USD N to USD N a month.

Kubernetes, `production`: the change asks the cluster for 0.6 vCPU and 1.125 GiB more, room worth USD N to USD N a month.

<details>
<summary>Infrastructure figures</summary>

Before the change the estimate was USD N a month. 4 cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each. Rows by quality: complete 3, defaulted_attribute 1.

| Project | Resource | Part | Service | Period | Amount | Monthly change | Basis |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `production` | `PersistentVolumeClaim shop/redis-data-cache-redis-replicas-1` | `storage` | `AmazonEC2` | MONTH | USD N | +USD N | Estimated |
| `europe` | `Service web/web-nginx` | `hours` | `AWSELB` | MONTH | USD N | USD N | Estimated |
| `production` | `PersistentVolumeClaim shop/redis-data-cache-redis-master-0` | `storage` | `AmazonEC2` | MONTH | USD N | USD N | Estimated |
| `production` | `PersistentVolumeClaim shop/redis-data-cache-redis-replicas-0` | `storage` | `AmazonEC2` | MONTH | USD N | USD N | Estimated |

Left out until the usage file states their quantities:

- In `europe`, `Service web/web-nginx`, data processed: `data_processed_gb`, at USD N per `GB`.
- In `europe`, `Service web/web-nginx`, public ipv4 addresses: `public_ipv4_addresses`, at USD N per `Hours`.
- In `europe`, `Service web/web-nginx`, internet egress: `internet_egress_gb`, at USD N per `GB`.

`costroid infra usage --plan plan.json` writes a usage file with a line for each value the plan does not hold.

</details>

<details>
<summary>What the pods ask for</summary>

**`europe`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `web/web-nginx` | 2, then 4 | 0.25 vCPU, 256 MiB | 0.25 vCPU, 256 MiB | 0.5 vCPU, 512 MiB | 1 vCPU, 1 GiB |

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

**`production`**

| Workload | Pods | One pod, before | One pod, after | All, before | All, after |
| --- | --- | --- | --- | --- | --- |
| Deployment `shop/shop` | 2, then 3 | 0.5 vCPU, 1 GiB | 0.5 vCPU, 1 GiB | 1 vCPU, 2 GiB | 1.5 vCPU, 3 GiB |
| StatefulSet `shop/cache-redis-replicas` | 1, then 2 | 0.1 vCPU, 128 MiB | 0.1 vCPU, 128 MiB | 0.1 vCPU, 128 MiB | 0.2 vCPU, 256 MiB |

HelmfileRelease `shop/cache` was rendered without the values of an encrypted file, which this check did not read. What they set, such as a number of pods, is not in this count.

The change also asks for 8 GiB more of volumes. The estimate prices them.

The room is priced on `m7g.xlarge` in eu-central-1, on demand at list price: 4 vCPU and 16 GiB for USD N in MONTH. The room is worth USD N where nodes run out of CPU first, and USD N where they run out of memory first. It is no charge of its own, so no total and no limit holds it.

Where a cluster has nodes of its own, the bill moves when a node is added or removed, and a change that fits in the free room adds nothing.

</details>

This is one run, not a total across runs.

