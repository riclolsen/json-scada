package clientapp

import (
	"net"
	"strings"
	"time"
	_ "time/tzdata" // the timeZone setting also works where the system has no zone files

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// Protocols of a connection.
const (
	ProtoSFTP         = "sftp"
	ProtoFTPS         = "ftps"
	ProtoFTPSImplicit = "ftps-implicit"
	ProtoFTP          = "ftp"
)

// Config is one FTP_SFTP connection document.
type Config struct {
	Number    int
	Name      string
	Protocol  string
	Addresses []string // host:port, tried in order

	Username   string
	Password   string
	KeyFile    string // SFTP sign-in key, or the key of the TLS client certificate
	Passphrase string

	HostKeyFingerprint string // SFTP, "SHA256:..."
	LegacyAlgorithms   bool
	Location           *time.Location // of the times of FTP listings

	RootCertFile  string
	LocalCertFile string
	PeerCertFiles []string // pinned server certificates
	ChainValidate bool

	Files jsfiles.Settings
}

var defaultPorts = map[string]string{ProtoSFTP: "22", ProtoFTPS: "21", ProtoFTPSImplicit: "990", ProtoFTP: "21"}

// ParseConfig reads a protocolConnections document.
func ParseConfig(doc bson.M) Config {
	ft := jsmongo.GetDoc(doc, "fileTransfer")
	str := func(d bson.M, k string) string { return strings.TrimSpace(jsmongo.GetString(d, k, "")) }
	c := Config{
		Number:             jsmongo.GetInt(doc, "protocolConnectionNumber", 0),
		Name:               str(doc, "name"),
		Protocol:           str(ft, "protocol"),
		Username:           str(doc, "username"),
		Password:           jsmongo.GetString(doc, "password", ""),
		KeyFile:            str(doc, "privateKeyFilePath"),
		Passphrase:         jsmongo.GetString(doc, "privateKeyPassphrase", ""),
		HostKeyFingerprint: str(ft, "hostKeyFingerprint"),
		LegacyAlgorithms:   jsmongo.GetBool(ft, "legacyAlgorithms", false),
		RootCertFile:       str(doc, "rootCertFilePath"),
		LocalCertFile:      str(doc, "localCertFilePath"),
		ChainValidate:      jsmongo.GetBool(doc, "chainValidation", false),
		Location:           time.UTC,
		Files:              jsfiles.ParseSettings(doc),
	}
	if defaultPorts[c.Protocol] == "" {
		c.Protocol = ProtoSFTP
	}
	if tz := str(ft, "timeZone"); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			c.Location = loc
		}
	}
	if p := str(doc, "peerCertFilePath"); p != "" {
		c.PeerCertFiles = []string{p}
	}
	c.PeerCertFiles = append(c.PeerCertFiles, jsmongo.GetStringArray(doc, "peerCertFilesPaths")...)
	for _, a := range jsmongo.GetStringArray(doc, "ipAddresses") {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(a); err != nil {
			a = net.JoinHostPort(strings.Trim(a, "[]"), defaultPorts[c.Protocol])
		}
		c.Addresses = append(c.Addresses, a)
	}
	return c
}
