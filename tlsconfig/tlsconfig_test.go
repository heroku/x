package tlsconfig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"
)

func TestModernCiphersExcludesInsecureSuites(t *testing.T) {
	insecure := make(map[uint16]string)
	for _, s := range tls.InsecureCipherSuites() {
		insecure[s.ID] = s.Name
	}
	for _, id := range ModernCiphers {
		if name, ok := insecure[id]; ok {
			t.Errorf("ModernCiphers includes insecure suite %s", name)
		}
	}
}

func TestNewNegotiatesPostQuantumKeyExchange(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	serverCfg := New()
	serverCfg.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}

	clientCfg := New()
	clientCfg.ServerName = "localhost"
	clientCfg.RootCAs = x509.NewCertPool()
	clientCfg.RootCAs.AddCert(leaf)

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	errc := make(chan error, 1)
	go func() { errc <- tls.Server(serverConn, serverCfg).Handshake() }()

	client := tls.Client(clientConn, clientCfg)
	if err := client.Handshake(); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("server handshake: %v", err)
	}

	if got := client.ConnectionState().CurveID; got != tls.X25519MLKEM768 {
		t.Errorf("key exchange = %s, want X25519MLKEM768", got)
	}
}
