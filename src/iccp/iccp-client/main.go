/*
 * ICCP/TASE.2 Client Driver for JSON-SCADA
 * {json:scada} - Copyright (c) 2020-present - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"github.com/riclolsen/tase2/mms"
	"github.com/riclolsen/tase2/secevent"
	"github.com/riclolsen/tase2/tase2"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// tagMapping maps a MongoDB tag to an ICCP ObjectRef.
type tagMapping struct {
	tag rtData
	ref tase2.ObjectRef
}

// refKey is the "Domain/Item" key of an ObjectRef.
func refKey(ref tase2.ObjectRef) string {
	return ref.Domain + "/" + ref.Item
}

// activeClient holds the live TASE2 client for a connection (for command forwarding).
type activeClient struct {
	mu       sync.Mutex
	client   *tase2.Client
	endpoint *tase2.Endpoint
	connName string
}

var (
	activeClients   = make(map[int]*activeClient)
	activeClientsMu sync.Mutex
)

func setActiveClient(connNumber int, ac *activeClient) {
	activeClientsMu.Lock()
	activeClients[connNumber] = ac
	activeClientsMu.Unlock()
}

func getActiveClient(connNumber int) *activeClient {
	activeClientsMu.Lock()
	defer activeClientsMu.Unlock()
	return activeClients[connNumber]
}

// removeActiveClient unregisters ac, unless a newer client of the same
// connection has replaced it already.
func removeActiveClient(connNumber int, ac *activeClient) {
	activeClientsMu.Lock()
	if activeClients[connNumber] == ac {
		delete(activeClients, connNumber)
	}
	activeClientsMu.Unlock()
}

func main() {
	log.SetOutput(os.Stdout)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.Printf("%s Version %s", DriverMsg, DriverVersion)
	log.Println("Usage: iccp-client [instance number] [log level] [config file name]")

	cfg, instanceNumber, instLogLevel := readConfigFile()
	setLogLevel(instLogLevel)
	configureTASE2Logging(currentLogLevel())
	maxTPDUSizeParam := readTuningInt(EnvPrefix+"MAX_TPDU_SIZE_PARAM", cfg.ICCPMaxTPDUSizeParam, 16)
	if maxTPDUSizeParam < 7 || maxTPDUSizeParam > 16 {
		LogMsg(LogLevelMin, "Config - Invalid max TPDU size parameter %d, using 16", maxTPDUSizeParam)
		maxTPDUSizeParam = 16
	}

	LogMsg(LogLevelMin, "Config - %s Version %s", DriverMsg, DriverVersion)
	LogMsg(LogLevelMin, "Config - Instance: %d", instanceNumber)
	LogMsg(LogLevelMin, "Config - Log level: %d", currentLogLevel())
	LogMsg(LogLevelMin, "Config - Max TPDU size parameter: %d", maxTPDUSizeParam)

	// Channel for data updates to MongoDB writer
	dataChan := make(chan dataUpdate, 50000)

	// Connect once. The MongoDB driver reconnects by itself, and every
	// goroutine started below retries its own operations, so the driver is
	// started exactly once: restarting it on a lost ping would duplicate the
	// writers, the command watcher and the ICCP associations.
	var clientMongo *mongo.Client
	for {
		var err error
		clientMongo, err = mongoConnect(cfg)
		if err == nil {
			break
		}
		LogMsg(LogLevelMin, "MongoDB - Connection error: %v", err)
		time.Sleep(5 * time.Second)
	}
	LogMsg(LogLevelMin, "MongoDB - Connected correctly to MongoDB server")

	db := clientMongo.Database(cfg.MongoDatabaseName)
	collectionInstances := db.Collection("protocolDriverInstances")
	collectionConnections := db.Collection("protocolConnections")
	collectionCommands := db.Collection("commandsQueue")
	collectionRtData := db.Collection("realtimeData")

	// Verify instance config exists
	inst, err := getInstanceConfig(collectionInstances, instanceNumber)
	if err != nil {
		LogMsg(LogLevelMin, "Config - %v", err)
		time.Sleep(5 * time.Second)
		os.Exit(1)
	}

	// Read connections
	connections, err := getConnections(collectionConnections, instanceNumber)
	if err != nil {
		LogMsg(LogLevelMin, "Config - %v", err)
		time.Sleep(5 * time.Second)
		os.Exit(2)
	}

	// Security events go to the secEvents collection; each connection has
	// its own security state (library policy, identity, detectors).
	secNodeName = cfg.NodeName
	jslog.SetLevel(currentLogLevel())
	secWriter = jssecevents.NewWriter(0)
	go runSecWriter(db.Collection(jssecevents.CollectionName))
	secs := make(map[int]*connSec, len(connections))
	for _, conn := range connections {
		secs[conn.ProtocolConnectionNumber] = newConnSec(conn)
	}

	// Start MongoDB writer goroutine
	go mongoWriter(collectionRtData, dataChan)

	// Start command change stream watcher
	go commandWatcher(collectionCommands, collectionRtData, connections, secs)

	// Start per-connection ICCP client goroutines
	runtimes := make([]*connRuntime, 0, len(connections))
	for _, conn := range connections {
		runtimes = append(runtimes, newConnRuntime(conn, dataChan))
	}
	initScan(runtimes)
	for _, rt := range runtimes {
		go rt.runScanGate()
		go runICCPConnection(rt, secs[rt.conn.ProtocolConnectionNumber], collectionRtData, collectionConnections, cfg, maxTPDUSizeParam)
	}

	// Start redundancy keepalive loop
	go func() {
		for {
			processRedundancy(collectionInstances, inst.ID, cfg)
			time.Sleep(5 * time.Second)
		}
	}()

	LogMsg(LogLevelMin, "ICCP - All connections started.")

	for {
		time.Sleep(5 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := clientMongo.Ping(ctx, nil)
		cancel()
		if err != nil {
			LogMsg(LogLevelMin, "MongoDB - Connection lost (driver keeps retrying): %v", err)
		}
	}
}

// runSecWriter delivers the security events, resuming after a failed
// insert (the writer keeps the events it could not store).
func runSecWriter(coll *mongo.Collection) {
	for {
		secWriter.RunWith(context.Background(), coll)
		time.Sleep(3 * time.Second)
	}
}

// connRuntime is the per-connection state that outlives one association: it
// publishes updates to the MongoDB writer and remembers the last update of
// each address, so tags can be invalidated (keeping their value) when data
// stops arriving.
type connRuntime struct {
	conn     protocolConnection
	dataChan chan<- dataUpdate
	sec      *connSec // security events; nil reports nothing

	mu       sync.Mutex
	last     map[string]dataUpdate // last queued update, by protocolSourceObjectAddress
	held     map[string]dataUpdate // updates the full channel refused, waiting to be queued: invalidations and the last values of suppressed points
	retrying bool                  // retryHeld is running
	asked    map[string]bool       // addresses to poll once (scangate.go)

	// gate holds the values of the suppressed points, by
	// protocolSourceObjectAddress (scangate.go).
	gate jsscan.Gate[string, dataUpdate]
}

func newConnRuntime(conn protocolConnection, dataChan chan<- dataUpdate) *connRuntime {
	r := &connRuntime{conn: conn, dataChan: dataChan,
		last: make(map[string]dataUpdate), held: make(map[string]dataUpdate), asked: make(map[string]bool)}
	r.gate.Returned = r.scanReturned
	return r
}

// publish queues an update for MongoDB. Nothing is written while this node is
// not the active one (the active node owns realtimeData). It returns false
// when the update was not queued. The value of a suppressed point may stay in
// the gate, which queues it later.
func (r *connRuntime) publish(upd dataUpdate) bool {
	if !isActive.Load() {
		return false
	}
	upd.protocolSourceConnectionNumber = float64(r.conn.ProtocolConnectionNumber)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.gate.Pass(upd.protocolSourceObjectAddress, upd.value, upd) {
		return true
	}
	if r.queue(upd) {
		return true
	}
	// An invalidation of this address is still waiting: this newer update
	// takes its place, so it is neither lost nor overwritten by the older one.
	if _, waiting := r.held[upd.protocolSourceObjectAddress]; waiting {
		r.held[upd.protocolSourceObjectAddress] = upd
	}
	return false
}

// queue puts an update on the writer's channel without blocking. r.mu is held,
// so the channel order of an address matches what last and held record.
func (r *connRuntime) queue(upd dataUpdate) bool {
	select {
	case r.dataChan <- upd:
	default:
		return false
	}
	r.last[upd.protocolSourceObjectAddress] = upd
	delete(r.held, upd.protocolSourceObjectAddress)
	return true
}

// invalidationRetry is how often refused invalidations are offered again.
const invalidationRetry = 100 * time.Millisecond

// startRetry runs retryHeld if something waits. r.mu is held.
func (r *connRuntime) startRetry() {
	if len(r.held) > 0 && !r.retrying {
		r.retrying = true
		go r.retryHeld()
	}
}

// retryHeld queues the held updates as the channel gets room. They are
// dropped if the node is deactivated: the active node owns realtimeData then.
func (r *connRuntime) retryHeld() {
	for {
		time.Sleep(invalidationRetry)
		r.mu.Lock()
		if !isActive.Load() {
			clear(r.held)
		}
		for _, u := range r.held {
			if !r.queue(u) {
				break
			}
		}
		done := len(r.held) == 0
		if done {
			r.retrying = false
		}
		r.mu.Unlock()
		if done {
			return
		}
	}
}

// seed records the last raw value stored in realtimeData for tags not seen
// yet, so they can be invalidated before any value is received.
func (r *connRuntime) seed(tags []rtData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range tags {
		addr := objAddrToString(t.ProtocolSourceObjectAddress)
		if _, seen := r.last[addr]; seen || t.SourceDataUpdate == nil || t.SourceDataUpdate.ValueAtSource == nil {
			continue
		}
		r.last[addr] = dataUpdate{
			protocolSourceObjectAddress: addr,
			value:                       *t.SourceDataUpdate.ValueAtSource,
			valueString:                 t.SourceDataUpdate.ValueStringAtSource,
			valueJson:                   t.SourceDataUpdate.ValueJsonAtSource,
			asdu:                        asduToString(t.ProtocolSourceASDU),
			invalid:                     t.SourceDataUpdate.InvalidAtSource,
		}
	}
}

// invalidate re-publishes the last value of the given addresses (all known
// addresses when addrs is nil) flagged invalid. Addresses already invalid or
// never seen are skipped, and those with their scan off: they are invalid, and
// blocked. An invalidation the full channel refuses is kept and
// retried. Returns how many were invalidated.
func (r *connRuntime) invalidate(addrs []string) int {
	if !isActive.Load() {
		return 0
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if addrs == nil {
		for a := range r.last {
			addrs = append(addrs, a)
		}
		for a := range r.held {
			addrs = append(addrs, a)
		}
	}

	// a value held from before must not make the point valid again
	r.gate.Drop(func(a string) bool { return slices.Contains(addrs, a) })
	n := 0
	for _, a := range addrs {
		if r.gate.Off(now, a) {
			continue
		}
		u, ok := r.held[a] // newer than last
		if !ok {
			u, ok = r.last[a]
		}
		if !ok || u.invalid {
			continue
		}
		u.protocolSourceConnectionNumber = float64(r.conn.ProtocolConnectionNumber)
		u.invalid = true
		u.timeTag = now
		u.timeTagAtSource = time.Time{}
		u.timeTagAtSourceOk = false
		if !r.queue(u) {
			r.held[a] = u
		}
		n++
	}
	r.startRetry()
	return n
}

// statsPeriod is how often the statistics of a connection are written.
const statsPeriod = 10 * time.Second

// runICCPConnection manages an ICCP connection lifecycle: connect, poll, subscribe, reconnect.
func runICCPConnection(rt *connRuntime, sec *connSec, collectionRtData *mongo.Collection, collectionConnections *mongo.Collection, cfg configData, maxTPDUSizeParam int) {
	conn := rt.conn
	connNumber := conn.ProtocolConnectionNumber
	rt.sec = sec
	endpointIdx := 0

	for {
		if !protocolRunning() {
			time.Sleep(2 * time.Second)
			continue
		}

		// Read tags assigned to this connection
		tags, err := getTagsForConnection(collectionRtData, connNumber)
		if err != nil {
			LogMsg(LogLevelMin, "ICCP %s - Error reading tags: %v", conn.Name, err)
			time.Sleep(10 * time.Second)
			continue
		}

		if len(tags) == 0 {
			LogMsg(LogLevelDetailed, "ICCP %s - No tags found; waiting...", conn.Name)
			time.Sleep(10 * time.Second)
			continue
		}
		rt.seed(tags)

		// Build tag mappings (MongoDB tag -> ICCP ObjectRef)
		mappings := buildTagMappings(tags)
		if len(mappings) == 0 {
			LogMsg(LogLevelMin, "ICCP %s - No valid tag mappings; waiting...", conn.Name)
			time.Sleep(10 * time.Second)
			continue
		}

		LogMsg(LogLevelNormal, "ICCP %s - Loaded %d tags (%d mappable)", conn.Name, len(tags), len(mappings))

		// Get server endpoint from config: try the configured endpoints in
		// turn, moving on to the next one after a failed connect.
		if len(conn.EndpointURLs) == 0 {
			LogMsg(LogLevelMin, "ICCP %s - No endpoint URLs configured!", conn.Name)
			time.Sleep(30 * time.Second)
			continue
		}
		endpointIdx %= len(conn.EndpointURLs)
		host, port := parseHostPort(conn.EndpointURLs[endpointIdx])

		// Set up AP titles
		localAP := defaultString(conn.LocalApTitle, fmt.Sprintf("1.1.999.%d", connNumber))
		localAE := defaultInt(conn.LocalAeQualifier, 12)
		remoteAP := defaultString(conn.RemoteApTitle, "1.1.999.1")
		remoteAE := defaultInt(conn.RemoteAeQualifier, 12)

		// Create TASE2 client
		ep := tase2.NewEndpoint(tase2.EndpointActive)
		ep.SetLocalAPTitle(localAP, localAE)
		ep.SetRemoteAPTitle(remoteAP, remoteAE)
		ep.SetMaxTPDUSizeParam(maxTPDUSizeParam)
		if conn.TimeoutMs > 0 {
			ep.SetConnectTimeout(time.Duration(conn.TimeoutMs) * time.Millisecond)
		}
		// Set before Connect so the handshake is attributed to the connection.
		ep.SetLogHandler(tase2LogHandler(conn.Name))
		if conn.Password != "" {
			ep.SetAuthenticationPassword(conn.Password)
		}

		// Secure ICCP (IEC 62351-3): TLS wraps the whole association.
		if conn.UseSecurity {
			if err := ep.EnableTLS(conn.LocalCertFilePath, conn.PrivateKeyFilePath, conn.RootCertFilePath, false); err != nil {
				LogMsg(LogLevelMin, "ICCP %s - TLS setup failed: %v", conn.Name, err)
				time.Sleep(30 * time.Second)
				continue
			}
			if conn.AutoAcceptUntrusted || !conn.ChainValidation {
				ep.SetTLSInsecureSkipVerify(true)
			}
			LogMsg(LogLevelNormal, "ICCP %s - TLS enabled (chain validation: %v)", conn.Name, conn.ChainValidation && !conn.AutoAcceptUntrusted)
		}

		// Security events: the connection's state is shared by its
		// successive associations (set before Connect, which reports).
		sec.attach(ep)

		client := tase2.NewClient(ep)
		if conn.TimeoutMs > 0 {
			client.MMSClient.SetResponseTimeout(time.Duration(conn.TimeoutMs) * time.Millisecond)
		}
		// A link loss ends the association at once instead of at the next
		// poll tick.
		lost := make(chan error, 1)
		client.OnConnectionLost(func(err error) {
			select {
			case lost <- err:
			default:
			}
		})

		LogMsg(LogLevelNormal, "ICCP %s - Connecting to %s:%d (AP: %s)", conn.Name, host, port, remoteAP)
		if err := ep.Connect(host, port); err != nil {
			LogMsg(LogLevelMin, "ICCP %s - Connect failed: %v", conn.Name, err)
			updateConnectionStats(collectionConnections, rt, sec, cfg, false)
			if n := rt.invalidate(nil); n > 0 {
				LogMsg(LogLevelNormal, "ICCP %s - Invalidated %d tag(s)", conn.Name, n)
			}
			endpointIdx++
			time.Sleep(10 * time.Second)
			continue
		}

		// Register the active client for command forwarding
		ac := &activeClient{
			client:   client,
			endpoint: ep,
			connName: conn.Name,
		}
		setActiveClient(connNumber, ac)
		sec.connected(true)

		// Discover domains
		domains, err := client.ListDomains()
		if err != nil {
			LogMsg(LogLevelMin, "ICCP %s - Cannot list domains: %v", conn.Name, err)
			removeActiveClient(connNumber, ac)
			client.Close()
			rt.invalidate(nil)
			time.Sleep(10 * time.Second)
			continue
		}
		LogMsg(LogLevelNormal, "ICCP %s - Discovered %d domain(s): %v", conn.Name, len(domains), domains)

		// Identify the server (MMS Identify and the TASE.2 system variables);
		// with peerIdentification off nothing is asked.
		if sec != nil && sec.ident {
			sec.identify(client, ep, net.JoinHostPort(host, strconv.Itoa(port)), mappedDomains(domains, mappings))
		}

		// Build a domain→item lookup from our mappings for DSTS value handling
		mappingByRef := make(map[string]*tagMapping)
		for i := range mappings {
			mappingByRef[refKey(mappings[i].ref)] = &mappings[i]
		}

		// Periodically poll for data (integrity reads)
		pollInterval := 30
		if conn.GiInterval > 0 {
			pollInterval = int(conn.GiInterval)
		}

		// Try to set up DSTS subscriptions (one per domain) for live updates.
		// Points in a subscribed dataset get change + integrity reports from
		// the server and are excluded from the client-side poll.
		subs, covered := setupDSTSSubscriptions(client, rt, domains, mappings, mappingByRef, pollInterval)

		// Do initial poll immediately (all tags, so covered points also get
		// an initial value before the first DSTS report arrives)
		performPoll(client, rt, mappings, nil)

		pollTicker := time.NewTicker(time.Duration(pollInterval) * time.Second)
		redundancyTicker := time.NewTicker(2 * time.Second)
		askedTicker := time.NewTicker(time.Second)

		// Stats update ticker (published once now, so the link shows up at once)
		updateConnectionStats(collectionConnections, rt, sec, cfg, true)
		statsTicker := time.NewTicker(statsPeriod)

		// Main poll loop
		connected := true
		for connected {
			select {
			case err := <-lost:
				LogMsg(LogLevelMin, "ICCP %s - Connection lost: %v", conn.Name, err)
				connected = false

			case <-redundancyTicker.C:
				if !protocolRunning() {
					LogMsg(LogLevelMin, "ICCP %s - Node inactive, closing association", conn.Name)
					connected = false
				}

			case <-pollTicker.C:
				if !isActive.Load() {
					continue
				}
				if _, _, _, err := client.ReadPeerIdentity(); err != nil {
					LogMsg(LogLevelMin, "ICCP %s - Connectivity check failed: %v", conn.Name, err)
					connected = false
					break
				}
				performPoll(client, rt, mappings, covered)

			case <-askedTicker.C:
				if isActive.Load() {
					if asked := rt.takeAsked(mappings); len(asked) > 0 {
						LogMsg(LogLevelNormal, "ICCP %s - Reading %d point(s): their scan is on again", conn.Name, len(asked))
						performPoll(client, rt, asked, nil)
					}
				}

			case <-statsTicker.C:
				updateConnectionStats(collectionConnections, rt, sec, cfg, true)
			}
		}

		pollTicker.Stop()
		redundancyTicker.Stop()
		askedTicker.Stop()
		statsTicker.Stop()

		// Cleanup: deactivate transfer sets (best effort), then Close (stops
		// the MMS receive loop and disconnects)
		removeActiveClient(connNumber, ac)
		if client.IsConnected() {
			for _, s := range subs {
				if err := stopDSTransferSet(client, s); err != nil {
					LogMsg(LogLevelDetailed, "ICCP %s - DSTS stop %s/%s: %v", conn.Name, s.domain, s.slot, err)
				}
			}
		}
		client.Close()
		updateConnectionStats(collectionConnections, rt, sec, cfg, false)
		if n := rt.invalidate(nil); n > 0 {
			LogMsg(LogLevelNormal, "ICCP %s - Invalidated %d tag(s)", conn.Name, n)
		}
		LogMsg(LogLevelNormal, "ICCP %s - Disconnected, reconnecting in 10s...", conn.Name)
		time.Sleep(10 * time.Second)
	}
}

// mappedDomains returns the server's domains that hold mapped points.
func mappedDomains(domains []string, mappings []tagMapping) []string {
	used := make(map[string]bool)
	for _, m := range mappings {
		used[m.ref.Domain] = true
	}
	var out []string
	for _, d := range domains {
		if used[d] {
			out = append(out, d)
		}
	}
	return out
}

// buildTagMappings converts MongoDB tags to ICCP ObjectRefs.
func buildTagMappings(tags []rtData) []tagMapping {
	var mappings []tagMapping
	for _, t := range tags {
		addr := strings.TrimSpace(objAddrToString(t.ProtocolSourceObjectAddress))
		if addr == "" {
			continue
		}

		parts := strings.SplitN(addr, "/", 2)
		if len(parts) != 2 {
			LogMsg(LogLevelDetailed, "TagMap - Invalid address format for %s: %s (expected Domain/Item)", t.Tag, addr)
			continue
		}

		mappings = append(mappings, tagMapping{
			tag: t,
			ref: tase2.ObjectRef{Domain: parts[0], Item: parts[1]},
		})
	}
	return mappings
}

// pollChunkSize limits how many object refs go into a single MMS Read request,
// to stay within the negotiated PDU size on large tag sets.
const pollChunkSize = 100

// performPoll reads mapped tags and publishes the updates. Points whose
// "Domain/Item" key is in skip (covered by an active DSTS subscription) are
// not polled, nor are those with their scan off; pass nil to poll everything. A point the server fails to
// return is invalidated.
func performPoll(client *tase2.Client, rt *connRuntime, mappings []tagMapping, skip map[string]bool) {
	if !isActive.Load() {
		return
	}
	var polled []tagMapping
	begin := time.Now()
	for _, m := range mappings {
		if skip[refKey(m.ref)] || rt.gate.Off(begin, objAddrToString(m.tag.ProtocolSourceObjectAddress)) {
			continue
		}
		polled = append(polled, m)
	}
	if len(polled) == 0 {
		return
	}

	count, failed, dropped := 0, 0, 0
	for start := 0; start < len(polled); start += pollChunkSize {
		end := start + pollChunkSize
		if end > len(polled) {
			end = len(polled)
		}
		chunk := polled[start:end]

		refs := make([]tase2.ObjectRef, len(chunk))
		for i, m := range chunk {
			refs[i] = m.ref
		}

		res, err := client.ReadMultipleResults(refs)
		if err != nil {
			LogMsg(LogLevelMin, "ICCP %s - Poll ReadMultiple error: %v", rt.conn.Name, err)
			return
		}

		now := time.Now()
		var failedAddrs []string
		for i, m := range chunk {
			if i >= len(res) || res[i].Value == nil {
				failedAddrs = append(failedAddrs, objAddrToString(m.tag.ProtocolSourceObjectAddress))
				if i < len(res) {
					rt.sec.readRefused(m, res[i].Err)
				}
				continue
			}
			if rt.publish(dataValueToUpdate(res[i].Value, m, now, rt.conn.HoursShift)) {
				count++
			} else {
				dropped++
			}
		}
		if len(failedAddrs) > 0 {
			failed += len(failedAddrs)
			rt.invalidate(failedAddrs)
		}
	}

	if dropped > 0 {
		LogMsg(LogLevelMin, "ICCP %s - Data channel full, discarded %d polled value(s)!", rt.conn.Name, dropped)
	}
	if failed > 0 {
		LogMsg(LogLevelDetailed, "ICCP %s - Poll: %d point(s) not returned by the server", rt.conn.Name, failed)
	}
	if count > 0 {
		LogMsg(LogLevelDetailed, "ICCP %s - Polled %d/%d values", rt.conn.Name, count, len(polled))
	}
}

// dstsSub identifies an activated DSTS subscription (for teardown).
type dstsSub struct {
	domain string
	slot   string
}

// jsScadaDataSetName is the domain-scope dataset the driver creates on the
// server with exactly the mapped points of that domain.
const jsScadaDataSetName = "JSSCADA_DS"

// maxFallbackDataSets bounds how many existing datasets are inspected when
// the driver cannot create its own.
const maxFallbackDataSets = 50

// stopDSTransferSet disables a transfer set. Some servers accept
// AllChangesReported and then refuse to stop the set while it has that option
// (SDG): it is enabled again without it and stopped.
func stopDSTransferSet(client *tase2.Client, s dstsSub) error {
	err := client.StopDSTransferSet(s.domain, s.slot)
	if err == nil {
		return nil
	}
	cfg, _, readErr := client.ReadDSTransferSet(s.domain, s.slot)
	if readErr != nil || !cfg.AllChangesReported {
		return err
	}
	cfg.AllChangesReported = false
	if client.EnableDSTransferSet(s.domain, s.slot, cfg) != nil {
		return err
	}
	return client.StopDSTransferSet(s.domain, s.slot)
}

// startDSTransferSet configures and enables a transfer set.
func startDSTransferSet(client *tase2.Client, ts tase2.ObjectRef, cfg tase2.DSTSConfig) error {
	if err := client.ConfigureDSTransferSet(ts.Domain, ts.Item, cfg); err != nil {
		return fmt.Errorf("configure: %w", err)
	}
	if err := client.StartDSTransferSet(ts.Domain, ts.Item); err != nil {
		return fmt.Errorf("activate: %w", err)
	}
	return nil
}

// setupDSTSSubscriptions sets up one DSTS subscription per domain that has
// mapped tags, so the server reports changes (RBE) plus periodic integrity
// snapshots instead of the client polling. Returns the activated
// subscriptions and the "Domain/Item" keys of the points they report.
func setupDSTSSubscriptions(
	client *tase2.Client,
	rt *connRuntime,
	domains []string,
	mappings []tagMapping,
	mappingByRef map[string]*tagMapping,
	pollInterval int,
) ([]dstsSub, map[string]bool) {
	var subs []dstsSub
	covered := make(map[string]bool)
	if len(domains) == 0 {
		return subs, covered
	}

	connName := rt.conn.Name
	hoursShift := rt.conn.HoursShift

	// Register the report callback BEFORE activating any transfer set so the
	// initial integrity report is not missed. A single callback serves all
	// domain subscriptions; values are matched via mappingByRef.
	client.OnDSTransferSetReport(func(report tase2.Report, finished bool) {
		if !finished || !isActive.Load() {
			return
		}
		count, dropped := 0, 0
		now := time.Now()
		for _, v := range report.Values {
			m, ok := mappingByRef[v.Domain+"/"+v.Item]
			if !ok {
				continue
			}
			if v.Value == nil {
				// In place: a report can carry later changes of the point.
				rt.invalidate([]string{objAddrToString(m.tag.ProtocolSourceObjectAddress)})
				continue
			}
			if rt.publish(dataValueToUpdate(v.Value, *m, now, hoursShift)) {
				count++
			} else {
				dropped++
			}
		}
		if dropped > 0 {
			LogMsg(LogLevelMin, "ICCP %s - Data channel full, discarded %d value(s) of DSTS report #%d!",
				connName, dropped, report.SeqNum)
		}
		LogMsg(LogLevelDetailed, "ICCP %s - DSTS report #%d: %d values (%d mapped)",
			connName, report.SeqNum, len(report.Values), count)
	})

	// Group mapped refs by domain
	refsByDomain := make(map[string][]tase2.ObjectRef)
	for _, m := range mappings {
		refsByDomain[m.ref.Domain] = append(refsByDomain[m.ref.Domain], m.ref)
	}

	for _, domain := range domains {
		refs := refsByDomain[domain]
		if len(refs) == 0 {
			continue
		}

		tsRef, err := allocateDSTransferSet(client, domain)
		if err != nil {
			LogMsg(LogLevelDetailed, "ICCP %s - Domain %s: no DSTS available (%v); will poll", connName, domain, err)
			continue
		}

		// Prefer a dataset containing exactly the mapped points of this
		// domain. A leftover from an earlier association (servers may keep
		// domain-scope datasets) can hold an outdated member list, so it is
		// deleted first. Fall back to the existing dataset that holds the
		// most mapped points; only those points are then left to DSTS.
		dsRef := tase2.ObjectRef{Domain: domain, Item: jsScadaDataSetName}
		members := refs
		if err := client.DeleteDataSet(domain + "/" + jsScadaDataSetName); err == nil {
			LogMsg(LogLevelDetailed, "ICCP %s - Deleted stale dataset %s/%s", connName, domain, jsScadaDataSetName)
		}
		if err := client.CreateDataSet(domain, jsScadaDataSetName, refs); err != nil {
			LogMsg(LogLevelDetailed, "ICCP %s - CreateDataSet %s/%s: %v", connName, domain, jsScadaDataSetName, err)
			dsRef, members = fallbackDataSet(client, domain, refs)
			if len(members) == 0 {
				LogMsg(LogLevelDetailed, "ICCP %s - No usable dataset for domain %s; will poll", connName, domain)
				continue
			}
		}

		// AllChangesReported: without it a point changing several times within
		// BufferTime is reported with its last value only.
		dstsCfg := tase2.DSTSConfig{
			DataSet:            dsRef,
			BufferTime:         1,
			IntegrityCheck:     pollInterval,
			RBE:                true,
			AllChangesReported: true,
			Conditions:         tase2.DSConditionChange | tase2.DSConditionIntegrity,
		}
		err = startDSTransferSet(client, tsRef, dstsCfg)
		if err != nil {
			LogMsg(LogLevelNormal, "ICCP %s - DSTS %s with AllChangesReported: %v; trying without it", connName, refKey(tsRef), err)
			dstsCfg.AllChangesReported = false
			err = startDSTransferSet(client, tsRef, dstsCfg)
		}
		if err != nil {
			LogMsg(LogLevelMin, "ICCP %s - DSTS %s: %v", connName, refKey(tsRef), err)
			continue
		}

		dsLabel := dsRef.Item
		if dsRef.Domain != "" {
			dsLabel = refKey(dsRef)
		}
		LogMsg(LogLevelNormal, "ICCP %s - DSTS subscription activated on %s -> %s (%d of %d mapped points)",
			connName, refKey(tsRef), dsLabel, len(members), len(refs))
		subs = append(subs, dstsSub{domain: tsRef.Domain, slot: tsRef.Item})
		for _, r := range members {
			covered[refKey(r)] = true
		}
	}

	return subs, covered
}

// allocateDSTransferSet obtains a DSTransferSet of a domain for this
// association: through Next_DSTransfer_Set as the standard requires, or, for
// servers without that pointer, the first transfer set the domain lists.
func allocateDSTransferSet(client *tase2.Client, domain string) (tase2.ObjectRef, error) {
	ref, err := client.ReadNextDSTransferSet(domain)
	if err == nil {
		return ref, nil
	}
	vars, listErr := client.ListDomainVariables(domain)
	if listErr != nil {
		return tase2.ObjectRef{}, err
	}
	if _, _, slots, _ := tase2.ClassifyDomainVariables(vars); len(slots) > 0 {
		return tase2.ObjectRef{Domain: domain, Item: slots[0]}, nil
	}
	return tase2.ObjectRef{}, err
}

// fallbackDataSet picks, among the existing domain- and VMD-scope datasets,
// the one holding the most of refs, and returns it with the refs it holds.
func fallbackDataSet(client *tase2.Client, domain string, refs []tase2.ObjectRef) (tase2.ObjectRef, []tase2.ObjectRef) {
	var candidates []tase2.ObjectRef
	if domSets, err := client.ListDomainDatasets(domain); err == nil {
		for _, n := range domSets {
			candidates = append(candidates, tase2.ObjectRef{Domain: domain, Item: strings.TrimPrefix(n, domain+"/")})
		}
	}
	if vmdSets, err := client.ListVMDDatasets(); err == nil {
		for _, n := range vmdSets {
			candidates = append(candidates, tase2.ObjectRef{Item: n})
		}
	}
	if len(candidates) > maxFallbackDataSets {
		candidates = candidates[:maxFallbackDataSets]
	}

	wanted := make(map[string]bool, len(refs))
	for _, r := range refs {
		wanted[refKey(r)] = true
	}
	var best tase2.ObjectRef
	var bestMembers []tase2.ObjectRef
	for _, c := range candidates {
		name := c.Item
		if c.Domain != "" {
			name = refKey(c)
		}
		members, err := client.GetDataSetMembers(name)
		if err != nil {
			continue
		}
		var held []tase2.ObjectRef
		for _, m := range members {
			if m.Domain == "" {
				m.Domain = domain
			}
			if wanted[refKey(m)] {
				held = append(held, m)
			}
		}
		if len(held) > len(bestMembers) {
			best, bestMembers = c, held
		}
	}
	return best, bestMembers
}

// dataValueToUpdate converts a TASE2 DataValue to a dataUpdate for MongoDB.
// ICCP typed points (RealQ, StateQTimeTag, ...Extended, etc.) are decoded into
// value + quality + source timestamp; plain MMS scalars are handled directly.
func dataValueToUpdate(dv *tase2.DataValue, m tagMapping, now time.Time, hoursShift float64) dataUpdate {
	upd := dataUpdate{
		protocolSourceObjectAddress: objAddrToString(m.tag.ProtocolSourceObjectAddress),
		asdu:                        asduToString(m.tag.ProtocolSourceASDU),
		timeTag:                     now,
		invalid:                     false,
	}

	if dv == nil {
		upd.invalid = true
		return upd
	}

	dp := tase2.DecodeICCPNamed(m.ref.Item, dv)

	switch {
	case dp.Real != nil:
		upd.value = *dp.Real
		upd.valueString = fmt.Sprintf("%f", *dp.Real)
	case dp.Discrete != nil:
		upd.value = float64(*dp.Discrete)
		upd.valueString = fmt.Sprintf("%d", *dp.Discrete)
	case dp.State != nil:
		// JSON-SCADA digitals are 0/1: ICCP On (closed) is 1, Off (open) 0.
		// The in-between and invalid states keep 0 flagged invalid, the
		// in-between one also transient (as IEC double points are).
		upd.valueString = dp.State.String()
		switch *dp.State {
		case tase2.StateOn:
			upd.value = 1
		case tase2.StateOff:
			upd.value = 0
		case tase2.StateIntermediate:
			upd.invalid = true
			upd.transient = true
		default:
			upd.invalid = true
		}
	default:
		// Not an ICCP typed point: plain MMS scalar handling
		switch {
		case dv.BoolVal != nil:
			if *dv.BoolVal {
				upd.value = 1
				upd.valueString = "true"
			} else {
				upd.value = 0
				upd.valueString = "false"
			}
			upd.valueJson = fmt.Sprintf("%v", *dv.BoolVal)
		case dv.UnsignedVal != nil:
			upd.value = float64(*dv.UnsignedVal)
			upd.valueString = fmt.Sprintf("%d", *dv.UnsignedVal)
		case dv.VisibleStringVal != "":
			upd.valueString = dv.VisibleStringVal
			if v, err := strconv.ParseFloat(dv.VisibleStringVal, 64); err == nil {
				upd.value = v
			}
			upd.valueJson = fmt.Sprintf("%q", dv.VisibleStringVal)
		case dv.BitStringVal != nil:
			upd.valueString = fmt.Sprintf("%x", dv.BitStringVal)
		case dv.OctetStringVal != nil:
			upd.valueString = fmt.Sprintf("%x", dv.OctetStringVal)
		default:
			upd.valueString = dv.String()
		}
	}

	if dp.Quality != nil {
		switch dp.Quality.Validity {
		case tase2.QualityInvalid:
			upd.invalid = true
		case tase2.QualityHeld, tase2.QualitySuspect:
			upd.notTopical = true
		}
		// Any current source other than telemetered means the value did not come
		// straight from the process: entered (manually substituted), calculated
		// or estimated all map to substitutedAtSource.
		switch dp.Quality.Source {
		case tase2.SourceEntered, tase2.SourceCalculated, tase2.SourceEstimated:
			upd.substituted = true
		}
	}

	// A time stamp the peer flags as invalid is not taken as a source time.
	timeInvalid := dp.Quality != nil && dp.Quality.Detail&tase2.QualityDetailTimeStampInvalid != 0
	if t, ok := dp.Time(); ok && !timeInvalid {
		upd.timeTagAtSource = iccpTimeStampToTime(t, hoursShift)
		upd.timeTagAtSourceOk = true
	}

	return upd
}

// iccpTimeStampToTime applies the connection's hoursShift to a decoded ICCP
// time stamp. The time is already absolute (GMTBasedS seconds, plus
// milliseconds for the 802 Ed.2 QTimeTagExtended types); hoursShift only
// compensates a peer that stamps local time instead of UTC.
func iccpTimeStampToTime(t time.Time, hoursShift float64) time.Time {
	return t.Add(time.Duration(hoursShift * float64(time.Hour)))
}

// updateConnectionStats updates the stats field on the protocol connection
// document; stats.peerIdentity is the server's last identity (kept while
// disconnected).
func updateConnectionStats(collectionConnections *mongo.Collection, rt *connRuntime, sec *connSec, cfg configData, isConnected bool) {
	conn := rt.conn
	filter := bson.D{
		{Key: "protocolConnectionNumber", Value: conn.ProtocolConnectionNumber},
	}
	stats := bson.D{
		{Key: "nodeName", Value: cfg.NodeName},
		{Key: "timeTag", Value: time.Now()},
		{Key: "isConnected", Value: isConnected},
	}
	for k, v := range rt.scanStats() {
		stats = append(stats, bson.E{Key: k, Value: v})
	}
	if id := sec.PeerIdentityDoc(); id != nil {
		stats = append(stats, bson.E{Key: "peerIdentity", Value: id})
	}
	update := bson.D{
		{Key: "$set", Value: bson.D{
			{Key: "stats", Value: stats},
		}},
	}
	_, err := collectionConnections.UpdateOne(context.TODO(), filter, update)
	if err != nil {
		LogMsg(LogLevelDetailed, "ICCP %s - Stats update error: %v", conn.Name, err)
	}
}

// mongoWriter receives data updates and bulk-writes them to MongoDB realtimeData.
func mongoWriter(collectionRtData *mongo.Collection, dataChan <-chan dataUpdate) {
	batch := make([]dataUpdate, 0, 5000)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case upd := <-dataChan:
			batch = append(batch, upd)

			if len(batch) >= 5000 {
				flushBatch(collectionRtData, batch)
				batch = batch[:0]
			}

		case <-ticker.C:
			if len(batch) > 0 {
				flushBatch(collectionRtData, batch)
				batch = batch[:0]
			}
		}
	}
}

// buildSourceDataUpdate creates a MongoDB update operation for a dataUpdate.
func buildSourceDataUpdate(upd dataUpdate) mongo.WriteModel {
	filter := bson.D{
		{Key: "protocolSourceConnectionNumber", Value: upd.protocolSourceConnectionNumber},
		{Key: "protocolSourceObjectAddress", Value: upd.protocolSourceObjectAddress},
	}

	asduAtSource := upd.asdu
	if asduAtSource == "" {
		asduAtSource = "unknown"
	}
	// No source time: store null rather than the zero time (year 1).
	var timeTagAtSource interface{}
	if upd.timeTagAtSourceOk {
		timeTagAtSource = upd.timeTagAtSource
	}

	update := bson.D{
		{Key: "$set", Value: bson.D{
			{Key: "sourceDataUpdate", Value: bson.D{
				{Key: "valueAtSource", Value: upd.value},
				{Key: "valueStringAtSource", Value: upd.valueString},
				{Key: "valueJsonAtSource", Value: upd.valueJson},
				{Key: "invalidAtSource", Value: upd.invalid},
				{Key: "notTopicalAtSource", Value: upd.notTopical},
				{Key: "substitutedAtSource", Value: upd.substituted},
				{Key: "blockedAtSource", Value: false},
				{Key: "overflowAtSource", Value: false},
				{Key: "transientAtSource", Value: upd.transient},
				{Key: "carryAtSource", Value: false},
				{Key: "asduAtSource", Value: asduAtSource},
				{Key: "causeOfTransmissionAtSource", Value: 20},
				{Key: "timeTag", Value: upd.timeTag},
				{Key: "timeTagAtSource", Value: timeTagAtSource},
				{Key: "timeTagAtSourceOk", Value: upd.timeTagAtSourceOk},
			}},
		}},
	}

	return mongo.NewUpdateOneModel().SetFilter(filter).SetUpdate(update)
}

// batchRounds splits a batch into bulk writes holding one update per point
// each: the nth update of a point is in the nth round. Rounds are written one
// after the other, so the updates of a point keep their order while those of
// different points can be written unordered.
func batchRounds(batch []dataUpdate) [][]mongo.WriteModel {
	type point struct {
		connection float64
		address    string
	}
	seen := make(map[point]int, len(batch))
	var rounds [][]mongo.WriteModel
	for _, upd := range batch {
		p := point{upd.protocolSourceConnectionNumber, upd.protocolSourceObjectAddress}
		n := seen[p]
		seen[p] = n + 1
		if n == len(rounds) {
			rounds = append(rounds, nil)
		}
		rounds[n] = append(rounds[n], buildSourceDataUpdate(upd))
	}
	return rounds
}

// flushBatch writes a batch of updates to MongoDB.
func flushBatch(collectionRtData *mongo.Collection, batch []dataUpdate) {
	for _, models := range batchRounds(batch) {
		res, err := collectionRtData.BulkWrite(
			context.Background(),
			models,
			options.BulkWrite().SetOrdered(false),
		)
		if err != nil {
			LogMsg(LogLevelMin, "MongoDB - Bulk write error: %v", err)
			continue
		}
		if res != nil {
			LogMsg(LogLevelDetailed, "MongoDB - Bulk write: %d matched, %d modified",
				res.MatchedCount, res.ModifiedCount)
		}
	}
}

// commandWatcher monitors the commandsQueue collection and forwards commands to ICCP servers.
func commandWatcher(collectionCommands *mongo.Collection, collectionRtData *mongo.Collection, connections []protocolConnection, secs map[int]*connSec) {
	connMap := make(map[int]*protocolConnection)
	for i := range connections {
		conn := connections[i]
		connMap[conn.ProtocolConnectionNumber] = &conn
	}

	for {
		pipeline := mongo.Pipeline{
			{{Key: "$match", Value: bson.D{{Key: "operationType", Value: "insert"}}}},
		}

		opts := options.ChangeStream().SetFullDocument(options.UpdateLookup)
		cs, err := collectionCommands.Watch(context.TODO(), pipeline, opts)
		if err != nil {
			LogMsg(LogLevelMin, "Commands CS - Error: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}

		LogMsg(LogLevelNormal, "Commands CS - Watching for commands...")

		for cs.Next(context.TODO()) {
			// The command belongs to this activation only: see stillOwner.
			epoch := deactivations.Load()
			if !isActive.Load() {
				continue
			}

			var event insertChange
			if err := cs.Decode(&event); err != nil {
				LogMsg(LogLevelMin, "Commands CS - Decode error: %v", err)
				continue
			}

			cmd := event.FullDocument
			connNumber := int(cmd.ProtocolSourceConnectionNumber)

			conn, ok := connMap[connNumber]
			if !ok {
				// The change stream sees every command in the queue, including
				// those of other drivers and instances. A connection this driver
				// does not own is not ours to cancel: just log it.
				LogMsg(LogLevelDetailed, "Commands CS - Connection %d not handled by this driver, ignoring command", connNumber)
				continue
			}
			sec := secs[connNumber]
			if !conn.CommandsEnabled {
				LogMsg(LogLevelMin, "Commands CS - Commands disabled for %s: %s", conn.Name, cmd.Tag)
				cancelCommand(collectionCommands, cmd.ID, "commands disabled")
				sec.commandRefused(secevent.KindCmdRejected, cmd, "", "", nil, "commands are disabled on the connection")
				continue
			}

			// Check for expired command
			if time.Since(cmd.TimeTag) > commandExpiry {
				LogMsg(LogLevelMin, "Commands CS - Command expired for %s: %s", conn.Name, cmd.Tag)
				cancelCommand(collectionCommands, cmd.ID, "expired")
				continue
			}

			// Look up the command tag in realtimeData to get the ICCP address
			var cmdTag rtData
			filter := bson.D{
				{Key: "tag", Value: cmd.Tag},
				{Key: "protocolSourceConnectionNumber", Value: float64(connNumber)},
				{Key: "origin", Value: "command"},
			}
			err := collectionRtData.FindOne(context.TODO(), filter).Decode(&cmdTag)
			if !stillOwner(epoch) {
				LogMsg(LogLevelMin, "Commands CS - Node no longer active, command dropped: %s", cmd.Tag)
				continue
			}
			if err != nil {
				LogMsg(LogLevelMin, "Commands CS - Cannot find command tag %s: %v", cmd.Tag, err)
				cancelCommand(collectionCommands, cmd.ID, "tag not found")
				if errors.Is(err, mongo.ErrNoDocuments) {
					sec.commandRefused(kindAccessTagUnknown, cmd, "", "", nil, "no command tag of the connection")
				}
				continue
			}

			// Parse ICCP address
			addr := strings.TrimSpace(objAddrToString(cmdTag.ProtocolSourceObjectAddress))
			parts := strings.SplitN(addr, "/", 2)
			if len(parts) != 2 {
				LogMsg(LogLevelMin, "Commands CS - Invalid ICCP address for %s: %s", cmd.Tag, addr)
				cancelCommand(collectionCommands, cmd.ID, "invalid ICCP address")
				continue
			}
			domain, item := parts[0], parts[1]

			// Try to use the active client for this connection
			ac := getActiveClient(connNumber)
			if ac != nil {
				ac.mu.Lock()
				if ac.client != nil {
					dv, err := sendCommand(ac.client, sec, collectionRtData, cmd, cmdTag, domain, item, epoch)
					ac.mu.Unlock()
					if errors.Is(err, errNotOwner) {
						// The queue document is left to the active node.
						LogMsg(LogLevelMin, "Commands CS - Node no longer active, command not sent: %s", cmd.Tag)
					} else if err != nil {
						LogMsg(LogLevelMin, "Commands CS - Command failed for %s/%s: %v", domain, item, err)
						cancelCommand(collectionCommands, cmd.ID, err.Error())
					} else {
						LogMsg(LogLevelNormal, "Commands CS - Command delivered via %s: %s/%s = %v",
							ac.connName, domain, item, dv.String())
						deliverCommand(collectionCommands, cmd.ID, true, "OK")
					}
				} else {
					ac.mu.Unlock()
					LogMsg(LogLevelMin, "Commands CS - Client nil for %s, cannot send command", conn.Name)
					cancelCommand(collectionCommands, cmd.ID, "no active ICCP connection")
				}
			} else {
				LogMsg(LogLevelMin, "Commands CS - No active client for %s, cannot send command", conn.Name)
				cancelCommand(collectionCommands, cmd.ID, "no active ICCP connection")
			}
		}

		if err := cs.Err(); err != nil {
			LogMsg(LogLevelMin, "Commands CS - Stream error: %v", err)
		}
		cs.Close(context.TODO())
		time.Sleep(5 * time.Second)
	}
}

// commandExpiry is how old a queued command may be when it is sent.
const commandExpiry = 10 * time.Second

// errNotOwner is returned for a command of an activation that has ended.
var errNotOwner = errors.New("node no longer active")

// sendCommand sends a command on the association of cl: with
// protocolSourceCommandUseSBO it first selects the control point (Select
// must succeed), then writes the value. Before the select and before the
// write the node must still be the one that received the command (epoch) and
// the command still fresh. A refusal is reported as a security event; the
// error is the reason to cancel the command with, except errNotOwner.
func sendCommand(cl *tase2.Client, sec *connSec, rt *mongo.Collection, cmd commandQueueEntry, cmdTag rtData, domain, item string, epoch uint64) (*tase2.DataValue, error) {
	maySend := func() error {
		if !stillOwner(epoch) {
			return errNotOwner
		}
		if time.Since(cmd.TimeTag) > commandExpiry {
			return errors.New("expired")
		}
		return nil
	}
	if err := maySend(); err != nil {
		return nil, err
	}
	dv, err := commandToDataValue(cmd)
	if err == nil {
		dv, err = adaptCommandValue(cl, sec, cmd, domain, item, dv)
	}
	if err != nil {
		sec.commandRefused(secevent.KindCmdRejected, cmd, domain, item, err, "command refused: "+err.Error())
		return nil, err
	}
	// Reading the point's type took time.
	if err := maySend(); err != nil {
		return nil, err
	}
	sec.commandSent(rt, cmd, cmdTag, domain, item)
	refused := func(stage string, err error) error {
		if kind, detail, ok := classifyCommandError(err); ok {
			sec.commandRefused(kind, cmd, domain, item, err, stage+": "+detail)
		}
		return fmt.Errorf("%s: %w", stage, err)
	}
	if cmdTag.ProtocolSourceCommandUseSBO {
		if err := selectControl(cl, domain, item); err != nil {
			return nil, refused("select", err)
		}
		if err := maySend(); err != nil {
			return nil, fmt.Errorf("after select: %w", err)
		}
	}
	if err := writeCommand(cl, domain, item, dv); err != nil {
		return nil, refused("operate", err)
	}
	return dv, nil
}

// checkInteger reports why v is not an integer of the given size.
func checkInteger(v float64, bits int, signed bool) error {
	if err := checkFinite(v); err != nil {
		return err
	}
	if v != math.Trunc(v) {
		return fmt.Errorf("value %v is not a whole number", v)
	}
	if bits <= 0 || bits > 64 {
		bits = 64
	}
	low, high, kind := 0.0, math.Ldexp(1, bits), "unsigned"
	if signed {
		low, high, kind = -math.Ldexp(1, bits-1), math.Ldexp(1, bits-1), "signed"
	}
	if v < low || v >= high {
		return fmt.Errorf("value %v is out of the range of a %d bit %s integer", v, bits, kind)
	}
	return nil
}

func checkFinite(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("value %v is not a finite number", v)
	}
	return nil
}

func checkFloat32(v float64) error {
	if err := checkFinite(v); err != nil {
		return err
	}
	if math.Abs(v) > math.MaxFloat32 {
		return fmt.Errorf("value %v is out of the range of a 32 bit float", v)
	}
	return nil
}

// commandToDataValue converts a command queue entry to a TASE2 DataValue. A
// numeric value the ASDU type cannot hold is an error: it is never wrapped or
// truncated.
func commandToDataValue(cmd commandQueueEntry) (*tase2.DataValue, error) {
	asdu := strings.ToLower(asduToString(cmd.ProtocolSourceASDU))

	if strings.Count(asdu, "[") > 0 {
		return tase2.NewVisibleStringValue(cmd.ValueString), nil
	}

	v := cmd.Value
	signed := func(bits int) (*tase2.DataValue, error) {
		if err := checkInteger(v, bits, true); err != nil {
			return nil, err
		}
		return tase2.NewIntegerValue(int64(v)), nil
	}
	unsigned := func(bits int) (*tase2.DataValue, error) {
		if err := checkInteger(v, bits, false); err != nil {
			return nil, err
		}
		return tase2.NewUnsignedValue(uint64(v)), nil
	}

	switch asdu {
	case "boolean":
		if err := checkFinite(v); err != nil {
			return nil, err
		}
		return tase2.NewBooleanValue(v != 0), nil
	case "sbyte":
		return signed(8)
	case "byte":
		return unsigned(8)
	case "int16":
		return signed(16)
	case "uint16":
		return unsigned(16)
	case "int32", "integer":
		return signed(32)
	case "uint32":
		return unsigned(32)
	case "int64":
		return signed(64)
	case "uint64":
		return unsigned(64)
	case "float":
		if err := checkFloat32(v); err != nil {
			return nil, err
		}
		return tase2.NewFloat32Value(float32(v)), nil
	case "string", "bytestring", "localizedtext", "qualifiedname", "nodeid", "guid":
		return tase2.NewVisibleStringValue(cmd.ValueString), nil
	default: // "double" and unknown types
		if err := checkFinite(v); err != nil {
			return nil, err
		}
		return tase2.NewFloat64Value(v), nil
	}
}

// adaptCommandValue coerces a command value to the type the server declares
// for the target control point, so a numeric command reaches a Real setpoint
// as float and a Command/Discrete point as integer regardless of the ASDU
// configured on the tag. If the type cannot be read, the value is unchanged.
// A value that cannot be coerced to the point's type is reported (it is
// still sent: the server decides). A number the point's type cannot hold
// (range, sign or fraction) is an error instead: the command is not sent.
func adaptCommandValue(client *tase2.Client, sec *connSec, cmd commandQueueEntry, domain, item string, dv *tase2.DataValue) (*tase2.DataValue, error) {
	spec, err := client.GetVariableType(tase2.ObjectRef{Domain: domain, Item: item})
	if err != nil || spec == nil {
		return dv, nil
	}
	wrongType := func(want string) {
		sec.emitOnce("type:"+domain+"/"+item, secevent.Event{Kind: kindCmdWrongType, Service: "write",
			Domain: domain, Item: item, Value: commandValueText(cmd),
			Detail: "command value is not a " + want + " as the control point is (tag " + cmd.Tag + ")"})
	}

	num, hasNum := dataValueToFloat(dv)
	if hasNum && dv.BoolVal == nil {
		num = cmd.Value // not rounded to the ASDU's float32
	}
	switch spec.Type {
	case mms.FloatingPoint, mms.Integer, mms.Unsigned, mms.Boolean:
		if !hasNum {
			wrongType("number")
		}
	case mms.VisibleString:
		if dv.Type != mms.VisibleString {
			wrongType("string")
		}
	}

	switch spec.Type {
	case mms.FloatingPoint:
		if !hasNum {
			break
		}
		if spec.FormatWidth <= 32 {
			if err := checkFloat32(num); err != nil {
				return nil, err
			}
		}
		if dv.FloatVal == nil {
			if spec.FormatWidth > 32 {
				return tase2.NewFloat64Value(num), nil
			}
			return tase2.NewFloat32Value(float32(num)), nil
		}
	case mms.Integer:
		if !hasNum {
			break
		}
		if err := checkInteger(num, spec.Size, true); err != nil {
			return nil, err
		}
		return tase2.NewIntegerValue(int64(num)), nil
	case mms.Unsigned:
		if !hasNum {
			break
		}
		if err := checkInteger(num, spec.Size, false); err != nil {
			return nil, err
		}
		return tase2.NewUnsignedValue(uint64(num)), nil
	case mms.Boolean:
		if dv.BoolVal == nil && hasNum {
			return tase2.NewBooleanValue(num != 0), nil
		}
	case mms.Structure:
		LogMsg(LogLevelMin, "Commands - Control point %s/%s is a structure; sending raw value (may be rejected)", domain, item)
		wrongType("structure")
	}
	return dv, nil
}

// dataValueToFloat extracts a numeric value from a scalar DataValue.
func dataValueToFloat(dv *tase2.DataValue) (float64, bool) {
	switch {
	case dv == nil:
		return 0, false
	case dv.FloatVal != nil:
		return *dv.FloatVal, true
	case dv.IntVal != nil:
		return float64(*dv.IntVal), true
	case dv.UnsignedVal != nil:
		return float64(*dv.UnsignedVal), true
	case dv.BoolVal != nil:
		if *dv.BoolVal {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// parseHostPort splits an endpoint ("host", "host:port", "[ipv6]:port", a
// bare IPv6 address, optionally prefixed by a scheme such as "iccp://") into
// host and port. The port defaults to 102.
func parseHostPort(endpointURL string) (string, int) {
	s := strings.TrimSpace(endpointURL)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	s = strings.TrimSuffix(s, "/")
	host, port := strings.Trim(s, "[]"), 102
	if h, p, err := net.SplitHostPort(s); err == nil {
		host = h
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	return host, port
}

func defaultString(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func defaultInt(i, def int) int {
	if i == 0 {
		return def
	}
	return i
}
