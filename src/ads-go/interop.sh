#!/bin/sh
# Runs TestInterop against the servers of https://github.com/otfabric/ads-interop
# in containers. Needs Docker and Go.
#   ./interop.sh                  every server
#   ./interop.sh beckhoff-dotnet  one of them
set -eu
cd "$(dirname "$0")"
VERSION=${VERSION:-v0.14.0}
NET=${NET:-ads-interop-jsonscada}
SUBNET=10.213.0
SERVERS=${*:-beckhoff-dotnet ads-async pyads ads-rs}
NAME=$NET-server

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM
cleanup
docker network create --subnet "$SUBNET.0/24" --gateway "$SUBNET.1" "$NET" >/dev/null

status=0
for server in $SERVERS; do
  image=ghcr.io/otfabric/ads-interop-$server:$VERSION
  caps=$(docker run --rm "$image" print-capabilities | tr -d ' ')
  served=$(echo "$caps" | sed -n 's/.*"serverOperations":\[\([^]]*\)\].*/\1/p')
  # Grouped read-write opens variables in groups. Without it, check that the
  # driver changes to single requests by itself, and ask for them too.
  case $served in
  *'"sum-read-write"'*) modes="grouped single" ;;
  *) modes="auto single" ;;
  esac
  # commands to direct addresses need writes by address
  write_raw=
  case $served in *'"write-raw"'*) write_raw=1 ;; esac
  types=
  case $served in *'"types"'*) types=1 ;; esac
  # Symbols need their entries: ads-rs has no symbols by name, and the entries
  # of pyads end their texts with spaces instead of zeros.
  case $server in
  pyads | ads-rs) kinds=direct ;;
  *) kinds="symbols direct" ;;
  esac
  for fixture in baseline types; do
    case $caps in
    *'"fixtures":['*"\"$fixture\""*) ;;
    *)
      echo "== $server: no fixture $fixture"
      continue
      ;;
    esac
    for kind in $kinds; do
      # direct addresses are of the baseline fixture only
      [ "$kind" = symbols ] || [ "$fixture" = baseline ] || continue
      direct=
      run=$modes
      # Direct addresses are read with sum-read (0xF080): beckhoff-dotnet has
      # no sum commands, and ads-rs has 0xF083 only.
      if [ "$kind" = direct ]; then
        direct=1
        case $server in
        beckhoff-dotnet | ads-rs) run="auto single" ;;
        *) run="grouped single" ;;
        esac
      fi
      for mode in $run; do
        docker rm -f "$NAME" >/dev/null 2>&1 || true
        # routes: the driver on this host, and the suite's client that writes
        docker run -d --name "$NAME" --network "$NET" --ip "$SUBNET.10" --read-only --tmpfs /run/ads-interop:uid=10001 \
          "$image" server --fixture "$fixture" --route "$SUBNET.1.1.1=$SUBNET.1" --route "192.0.2.20.1.1=$SUBNET.20" >/dev/null
        i=0
        until docker exec "$NAME" test -f /run/ads-interop/ready 2>/dev/null; do
          i=$((i + 1))
          [ $i -lt 100 ] || { docker logs "$NAME"; exit 1; }
          sleep 0.2
        done
        echo "== $server, fixture $fixture, $kind, $mode requests"
        ADS_INTEROP_MODE=$mode ADS_INTEROP_DIRECT=$direct ADS_INTEROP_TYPES=$types ADS_INTEROP_FIXTURE=$fixture ADS_INTEROP_WRITE_RAW=$write_raw \
          ADS_INTEROP_HOST=$SUBNET.10 ADS_INTEROP_LOCAL_NETID=$SUBNET.1.1.1 \
          ADS_INTEROP_WRITE="docker run --rm --network $NET --ip $SUBNET.20 ghcr.io/otfabric/ads-interop-adslib:$VERSION client write --host $SUBNET.10 --target-netid 192.0.2.10.1.1 --target-port 25000 --local-netid 192.0.2.20.1.1" \
          go test -count=1 -run '^TestInterop$' -v ./internal/clientapp || status=1
      done
    done
  done
done
exit $status
