#!/bin/sh
set -eu

nats_url=${NATS_URL:-nats://nats:4222}
attempt=0
while ! nats --server "$nats_url" stream ls >/dev/null 2>&1; do
	attempt=$((attempt + 1))
	if [ "$attempt" -ge 30 ]; then
		echo "NATS did not become ready" >&2
		exit 1
	fi
	sleep 1
done

ensure_stream() {
	name=$1
	shift
	if nats --server "$nats_url" stream info "$name" >/dev/null 2>&1; then
		return
	fi
	nats --server "$nats_url" stream add "$name" "$@" --defaults
}

ensure_consumer() {
	stream=$1
	durable=$2
	filter=$3
	if nats --server "$nats_url" consumer info "$stream" "$durable" >/dev/null 2>&1; then
		return
	fi
	nats --server "$nats_url" consumer add "$stream" "$durable" \
		--filter "$filter" --pull --deliver all --ack explicit \
		--max-deliver=-1 --wait=2m --max-pending=64 --defaults
}

ensure_stream JUDGIFY_JOBS \
	--subjects 'judgify.jobs.dispatch.requested' \
	--storage file --retention work --discard new \
	--max-bytes 5G --max-msg-size 4194304 --dupe-window 2m
ensure_stream JUDGIFY_EVENTS \
	--subjects 'judgify.events.>' \
	--storage file --retention limits --discard new \
	--max-age 168h --max-bytes 5G --max-msg-size 4194304 --dupe-window 2m
ensure_stream JUDGIFY_PARKING \
	--subjects 'judgify.parking.>' \
	--storage file --retention limits --discard new \
	--max-age 720h --max-bytes 2G --max-msg-size 4194304 --dupe-window 2m

ensure_consumer JUDGIFY_JOBS judge-executor judgify.jobs.dispatch.requested
ensure_consumer JUDGIFY_EVENTS solve-reward-projector judgify.events.problem.solve_status_changed.v1
