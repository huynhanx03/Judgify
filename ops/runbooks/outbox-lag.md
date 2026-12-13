# Durable outbox lag or dead events

## Symptoms

The product dashboard shows pending/dead counts, oldest pending age, and replay
lag. API readiness may fail only when the critical dispatcher itself cannot
make progress; a bounded optional projection can report degraded.

## Containment and diagnosis

Keep PostgreSQL authoritative. Do not delete, mutate payloads, or publish
directly to WebSockets. Pause the affected dispatcher through its supported
operation when repeated attempts amplify load. Correlate application logs by
the event's origin CID; keep event IDs out of metric labels.

```sh
docker compose --env-file /etc/judgify/env.production --file deploy/compose.production.yml \
  exec -T api wget --quiet --output-document=- http://127.0.0.1:9090/ready
scripts/deploy/status.sh
```

Inspect dead/replay state through the admin operations UI or supported
operator command. Expected output identifies a stable error code and handler,
not raw payload data.

## JetStream delivery

The worker relays PostgreSQL outbox events into JetStream. Check
`judgify_jetstream_consumer_messages{consumer="solve_reward",state="pending"}`
for unacknowledged deliveries and
`judgify_jetstream_stream_stats{stream="parking",kind="messages"}` for parked
messages. A growing pending count means the consumer is behind; any parking
message needs payload inspection and an operator replay after the handler issue
is fixed. The PostgreSQL transition history and reward ledger remain the
reconciliation source of truth.

## Recovery

Fix or roll back the deterministic handler, then use the fenced replay
operation. Unknown event types remain dead until a reviewed route exists.
Recovery requires pending age below 60 seconds, no unexpected dead events, and
reconciler equality for reward, material-view, notification, contest, and
rating projections. Record replay actor, reason, CID, event count, release,
and post-reconcile evidence.
