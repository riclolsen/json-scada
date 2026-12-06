---
name: json-scada-docker-ha
description: Configure, review, or test JSON-SCADA Docker deployments, especially three-node Swarm redundancy with MongoDB, Patroni-managed TimescaleDB, and automated failover. Use for questions about replica sets, per-node configuration, the historian writer endpoint, SQL spools, or Docker failover drills.
---

# JSON-SCADA Docker and Swarm redundancy

Use the [Docker image guide](../../../docs/docker_image.md) for image startup and the [three-node Swarm procedure](../../../docs/docker_image.md#three-node-redundant-docker-swarm) for a redundant deployment. For the Compose demo workflow, read `demo-docker/README.md`. Base commands and version choices on the guide and templates in the current checkout.

## Swarm configuration

- Keep three active Swarm managers and three data-bearing MongoDB members, with one member and its persistent volume pinned to each host. Resolve the published JSON-SCADA image tag to one digest for all services. Verify the digest against the registry when the request calls for the latest image.
- Give each host its own JSON-formatted `json-scada.conf`. Match the unique `nodeName` values in the processor and driver instance allowlists. Treat Swarm placement hostnames, SCADA identities, and MongoDB service DNS names as separate settings. Use a shared replica-set URI with all member names. Reserve `directConnection=true` for localhost bootstrap.
- Start the image's SCADA executables explicitly in Swarm. The default Supervisor startup starts local databases and runs demo initialization. Bootstrap the authenticated replica set and seed the base schema once for fresh installs. For an existing installation, preserve its volumes and follow the applicable restore or migration procedure.
- Deploy the separate [historian stack](../../../conf-templates/swarm-postgres.yml) with [Patroni](../../../conf-templates/swarm-patroni.yml) and [HAProxy](../../../conf-templates/swarm-postgres-haproxy.cfg). Keep each PostgreSQL and etcd member pinned to its volume and host. Point every HMI and SQL loader at `pg-primary:5432`, whose proxies route SQL to the member that passes Patroni's `/primary` check.
- Use one [SQL loader](../../../src/process_pg_sql/README.md) per host-local spool and share that volume with the processor on the same host. Keep the guide's MongoDB operation timeout and client TCP settings when adapting the example. A surviving process can keep a socket open to a lost member or proxy after a new primary is elected.
- Keep database ports on the private overlays. Use the same HMI JWT signing secret across replicas and mount credentials through Swarm secrets. To change a mounted node configuration, create a versioned secret and update the affected services to mount it at the existing path.

## Verification and triage

- Render the historian manifest with `docker stack config -c conf-templates/swarm-postgres.yml`. Check placement, volume names, overlay membership, secret targets, and service discovery before starting a live drill.
- Use a disposable Swarm with three independent Docker Engines for a host-loss test. Run one outage at a time and restore quorum and replication before the next. Check that MongoDB accepts a majority write, `pg-primary` reaches the elected writable PostgreSQL server, a queued SQL file drains, and one HMI session works across replicas.
- Follow one known simulator point from acquisition through the processor to new historian rows. Check the processor and driver owners independently of the MongoDB and PostgreSQL primaries. A running task or a sample from seeded data alone cannot establish that acquisition recovered.
- If a database has elected a primary and fresh data has stalled, inspect client and loader logs, the pending SQL files, and the health of the writer proxies. Check whether a surviving client still has a connection to the failed host before restarting anything, since a restart can mask the reconnect failure.
- Record which checks ran on real Swarm tasks and which used a single Engine or static validation. Report failover time from loss of the host to resumed writes or samples, using the condition you actually observed.
