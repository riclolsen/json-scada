package clientapp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"maps"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/secure"
	"github.com/otfabric/go-ads/server"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// watchOften makes the state and the revision be asked often; it is called
// before the driver, so that the driver ends before the period is restored.
func watchOften(t *testing.T) {
	old := watchPeriod
	watchPeriod = 100 * time.Millisecond
	t.Cleanup(func() { watchPeriod = old })
}

func runtimeStat(c *Connection, key string) any {
	r, _ := stat(c, "runtimes").(bson.M)["851"].(bson.M)
	return r[key]
}

func subscribing(over bson.M) bson.M {
	doc := bson.M{"useNotifications": true, "notificationCycle": 10.0, "pollingInterval": 60000.0}
	maps.Copy(doc, over)
	return doc
}

func TestNotifications(t *testing.T) {
	s := plcWithTypes(t)
	db := newFakeDB(tagDoc(1, "Main.count", ""), tagDoc(2, "Main.color", ""), tagDoc(3, "Main.sample", ""),
		tagDoc(4, "Main.real", ""))
	over := subscribing(bson.M{"maxNotifications": 2.0, "pollingInterval": 100.0})
	over["ipAddresses"] = bson.A{serve(t, s)}
	c := newDriver(t, db, over)
	c.Start()
	eventually(t, "subscribed", func() bool { return runtimeStat(c, "subscribed") == 2 })
	if p := runtimeStat(c, "polled"); p != 2 {
		t.Error("polled", p)
	}
	eventually(t, "values", func() bool { return db.is(1, -7) && db.is(2, 3) })
	if ok, _ := db.value(1)["timeTagAtSourceOk"].(bool); ok {
		t.Error("the first value has a source time")
	}
	set(t, s, "Main.count", le16(5))
	eventually(t, "change", func() bool { return db.is(1, 5) })
	eventually(t, "source time", func() bool {
		set(t, s, "Main.count", le16(6))
		time.Sleep(50 * time.Millisecond)
		set(t, s, "Main.count", le16(7))
		ok, _ := db.value(1)["timeTagAtSourceOk"].(bool)
		return ok
	})
	if stat(c, "samples").(int64) == 0 {
		t.Error("no samples counted")
	}
	// the polled ones: beyond the limit, and a structure is never subscribed
	set(t, s, "Main.real", le32(0x40000000))
	eventually(t, "polled change", func() bool { return db.is(4, 2) })
}

func TestStateStop(t *testing.T) {
	watchOften(t)
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	over := subscribing(nil)
	over["ipAddresses"] = bson.A{serve(t, s)}
	c := newDriver(t, db, over)
	w := jssecevents.NewWriter(100)
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	c.Start()
	eventually(t, "value", func() bool { return db.is(1, 1) && !db.invalid(1) })
	s.SetState(adscodec.DeviceState{ADS: adscodec.StateStop})
	eventually(t, "not topical", func() bool {
		v := db.value(1)
		return db.invalid(1) && v["notTopicalAtSource"] == true
	})
	set(t, s, "Main.v", le16(2))
	s.SetState(adscodec.DeviceState{ADS: adscodec.StateRun})
	eventually(t, "again", func() bool {
		return db.is(1, 2) && !db.invalid(1) && db.value(1)["notTopicalAtSource"] == false
	})
	eventually(t, "events", kinds(w, KindRemoteState))
}

// kinds reports when all of the event kinds have been emitted.
func kinds(w *jssecevents.Writer, want ...string) func() bool {
	return func() bool {
		for {
			select {
			case e := <-w.C():
				want = slices.DeleteFunc(want, func(k string) bool { return k == e.Kind })
			default:
				return len(want) == 0
			}
		}
	}
}

const onlineChanges = "TwinCAT_SystemInfoVarList._AppInfo.OnlineChangeCnt"

func TestOnlineChange(t *testing.T) {
	for name, notify := range map[string]bool{"polled": false, "subscribed": true} {
		t.Run(name, func(t *testing.T) {
			watchOften(t)
			s := newPLC(t, 851, routed())
			add(t, s, "Main.a", "INT", le16(1)...)
			add(t, s, "Main.gone", "INT", le16(2)...)
			add(t, s, "Main.b", "INT", le16(3)...)
			add(t, s, onlineChanges, "UDINT", le32(0)...)
			db := newFakeDB(tagDoc(1, "Main.a", ""), tagDoc(2, "Main.gone", ""), tagDoc(3, "Main.b", ""))
			c := newDriver(t, db, bson.M{"ipAddresses": bson.A{serve(t, s)}, "useNotifications": notify, "notificationCycle": 10.0})
			w := jssecevents.NewWriter(100)
			c.SetSecurity(w, jssecevents.Origin{}, nil)
			c.Start()
			eventually(t, "values", func() bool { return db.is(1, 1) && db.is(2, 2) && db.is(3, 3) })
			if notify {
				eventually(t, "subscribed", func() bool { return runtimeStat(c, "subscribed") == 3 })
			}
			entry := func(name string) adscodec.Symbol {
				sym, ok := s.Lookup(name)
				if !ok {
					t.Fatal("no symbol " + name)
				}
				return sym
			}
			a, b, gone, cnt := entry("Main.a"), entry("Main.b"), entry("Main.gone"), entry(onlineChanges)
			// a and b change places, and another variable takes a new one
			a.Offset, b.Offset = b.Offset, a.Offset
			other := gone
			other.Name = "Main.other"
			if _, err := s.OnlineChange(server.Program{Symbols: []adscodec.Symbol{a, b, other, cnt},
				Set: []server.Value{{Name: onlineChanges, Data: le32(1)}}}); err != nil {
				t.Fatal(err)
			}
			eventually(t, "gone", func() bool { return db.invalid(2) })
			eventually(t, "program", func() bool { return stat(c, "programChanges").(int64) == 1 })
			set(t, s, "Main.a", le16(11))
			set(t, s, "Main.b", le16(13))
			eventually(t, "moved", func() bool { return db.is(1, 11) && db.is(3, 13) })
			// the last value of a tag that is gone is kept, never another one's
			if db.value(2)["valueAtSource"] != 2.0 || !db.invalid(2) {
				t.Error("gone", db.value(2))
			}
			eventually(t, "event", kinds(w, KindProgramChanged))
		})
	}
}

// fakeTags is realtimeData for automatic tags.
type fakeTags struct {
	mu   sync.Mutex
	db   *fakeDB
	next float64
}

func (f *fakeTags) Existing(context.Context) ([]bson.M, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	return slices.Clone(f.db.docs), nil
}
func (f *fakeTags) NextKey(context.Context) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	return f.next
}
func (f *fakeTags) Insert(_ context.Context, doc bson.M) error {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	f.db.docs = append(f.db.docs, doc)
	return nil
}
func (f *fakeTags) SetCommandOf(_ context.Context, id any, cmd float64) error {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, d := range f.db.docs {
		if d["_id"] == id {
			d["commandOfSupervised"] = cmd
		}
	}
	return nil
}

func (f *fakeTags) addresses() (out []string) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, d := range f.db.docs {
		a := d["protocolSourceObjectAddress"].(string)
		if d["origin"] == "command" {
			a += ";cmd"
		}
		out = append(out, a)
	}
	slices.Sort(out)
	return out
}

func TestAutoTags(t *testing.T) {
	for _, tc := range []struct {
		name string
		over bson.M
		want []string
	}{
		{"all", bson.M{}, []string{"Main.big", "Main.color", "Main.count", "Main.date", "Main.flag", "Main.level",
			"Main.list[0]", "Main.list[1]", "Main.list[2]", "Main.name", "Main.real", "Main.sample.on",
			"Main.sample.since", "Main.time", "Main.tod"}},
		{"topics", bson.M{"topics": bson.A{"main.sample", "MAIN.list[1]", "*.count"}, "autoCreateCommandTags": true},
			[]string{"Main.count", "Main.count;cmd", "Main.list[1]", "Main.list[1];cmd", "Main.sample.on",
				"Main.sample.on;cmd", "Main.sample.since", "Main.sample.since;cmd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := plcWithTypes(t)
			db := newFakeDB()
			over := bson.M{"ipAddresses": bson.A{serve(t, s)}, "autoCreateTags": true, "giInterval": 5.0}
			maps.Copy(over, tc.over)
			c := newDriver(t, db, over)
			store := &fakeTags{db: db, next: 100}
			c.Tags = store
			c.Start()
			eventually(t, "tags", func() bool { return len(store.addresses()) >= len(tc.want) })
			time.Sleep(200 * time.Millisecond)
			if got := store.addresses(); !slices.Equal(got, tc.want) {
				t.Fatalf("got %q", got)
			}
			// the new tags are read
			eventually(t, "values", func() bool {
				db.mu.Lock()
				defer db.mu.Unlock()
				n := 0
				for _, v := range db.sets {
					if v["invalidAtSource"] == false {
						n++
					}
				}
				return n >= len(tc.want)/2
			})
			// a second pass creates nothing
			if n, err := c.storeTags(context.Background(), context.Background(), 851, []variable{{name: "MAIN.COUNT", typ: "INT", readOnly: true}}); n != 0 || err != nil {
				t.Error(n, err, store.addresses())
			}
		})
	}
}

func TestAutoTagLimit(t *testing.T) {
	db := newFakeDB()
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 7.0, "name": "PLC"}), db)
	c.Tags = &fakeTags{db: db}
	found := make([]variable, maxAutoTags+5)
	for i := range found {
		found[i] = variable{name: "GVL.v" + strings.Repeat("x", i/1000) + string(rune('a'+i%26)) + big.NewInt(int64(i)).String(), typ: "INT"}
	}
	n, err := c.storeTags(context.Background(), context.Background(), 851, found)
	if err != nil || n != maxAutoTags {
		t.Fatal(n, err)
	}
	if !strings.Contains(stat(c, "lastError").(string), "no more automatic tags") {
		t.Error(stat(c, "lastError"))
	}
}

// certificate writes a self-signed certificate and its key.
func certificate(t *testing.T, name string) (pair tls.Certificate, certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath, keyPath = filepath.Join(dir, name+".crt"), filepath.Join(dir, name+".key")
	cpem := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	kpem := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder})
	if err := os.WriteFile(certPath, cpem, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, kpem, 0o600); err != nil {
		t.Fatal(err)
	}
	if pair, err = tls.X509KeyPair(cpem, kpem); err != nil {
		t.Fatal(err)
	}
	return pair, certPath, keyPath
}

func TestSecureADS(t *testing.T) {
	routerPair, routerCert, _ := certificate(t, "router")
	clientPair, clientCert, clientKey := certificate(t, "client")
	_, otherCert, _ := certificate(t, "other")
	leaf, err := x509.ParseCertificate(clientPair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	s := newPLC(t, 851, routed(), server.WithTLS(secure.Server{Certificate: routerPair, NetID: plcNetID,
		Peers: []secure.Peer{{NetID: localNetID, Fingerprints: []secure.Fingerprint{secure.FingerprintOf(leaf)}}}}))
	add(t, s, "Main.v", "INT", le16(7)...)
	addr := serve(t, s)
	over := func(trust bson.M) bson.M {
		doc := bson.M{"useSecurity": true, "localCertFilePath": clientCert, "privateKeyFilePath": clientKey}
		maps.Copy(doc, trust)
		return doc
	}

	for name, trust := range map[string]bson.M{
		"fingerprint": {"peerCertFilesPaths": bson.A{routerCert}},
		"ca":          {"rootCertFilePath": routerCert},
	} {
		t.Run(name, func(t *testing.T) {
			db := newFakeDB(tagDoc(1, "Main.v", ""))
			c := startDriver(t, db, addr, over(trust))
			eventually(t, "value", func() bool { return db.is(1, 7) })
			eventually(t, "certificate", func() bool {
				id, _ := stat(c, "peerIdentity").(bson.M)
				return id != nil && id["certificate"] != nil
			})
		})
	}
	t.Run("wrong certificate", func(t *testing.T) {
		db := newFakeDB(tagDoc(1, "Main.v", ""))
		doc := over(bson.M{"peerCertFilesPaths": bson.A{otherCert}})
		doc["ipAddresses"] = bson.A{addr}
		c := newDriver(t, db, doc)
		w := jssecevents.NewWriter(100)
		c.SetSecurity(w, jssecevents.Origin{}, nil)
		c.Start()
		eventually(t, "rejected", kinds(w, KindCertRejected))
		if db.is(1, 7) || online(c)() {
			t.Error("connected with a certificate that is not trusted")
		}
	})
	for name, doc := range map[string]bson.M{
		"no certificate": {"useSecurity": true, "rootCertFilePath": routerCert},
		"no trust":       over(nil),
		"both trusts":    over(bson.M{"rootCertFilePath": routerCert, "peerCertFilesPaths": bson.A{routerCert}}),
	} {
		doc["ipAddresses"] = bson.A{addr}
		if err := Normalize(doc).Validate(); err == nil || !strings.Contains(err.Error(), "useSecurity") {
			t.Error(name, err)
		}
	}
}

func TestIdentityChange(t *testing.T) {
	c := NewConnection(Normalize(bson.M{"name": "PLC"}), newFakeDB())
	w := jssecevents.NewWriter(100)
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	e := Endpoint{Host: "127.0.0.1", Port: DefaultPort}
	c.secIdentified(e, bson.M{"netId": "1.2.3.4.1.1"}, map[string]string{"runtime|" + e.String() + "|851": "PLC 3.1.1"})
	if !kinds(w, KindPeerIdentified)() {
		t.Fatal("not identified")
	}
	// a second process knows it from the stored identity
	stored := c.peerIdentity()
	c = NewConnection(Normalize(bson.M{"name": "PLC"}), newFakeDB())
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	c.seedIdentity(stored)
	c.secIdentified(e, bson.M{"netId": "1.2.3.4.1.1"}, map[string]string{"runtime|" + e.String() + "|851": "PLC 3.1.2"})
	got := <-w.C()
	if got.Kind != KindPeerIdentityChanged || got.Previous != "PLC 3.1.1" || got.Value != "PLC 3.1.2" {
		t.Error(got)
	}
	if len(w.C()) != 0 {
		t.Error("more events", <-w.C())
	}
}
