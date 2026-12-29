package email

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func smtpFixture(t *testing.T, security string, rejectAt string, code int, stall bool) (SMTPSender, *sync.WaitGroup) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	pk, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		t.Fatal(e)
	}
	pair, e := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { listener.Close() })
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	p, _ := strconv.Atoi(port)
	s := SMTPSender{Host: host, Port: p, From: "sender@example.test", Username: "user", Password: "pass", Security: security, Timeout: time.Second, TLSConfig: &tls.Config{RootCAs: roots}}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if security == "tls" {
			conn = tls.Server(conn, tlsCfg)
		}
		if stall {
			_, _ = io.Copy(io.Discard, conn)
			return
		}
		reader := bufio.NewReader(conn)
		write := func(v string) { _, _ = fmt.Fprint(conn, v+"\r\n") }
		write("220 test SMTP")
		for {
			line, e := reader.ReadString('\n')
			if e != nil {
				return
			}
			command := strings.Fields(line)
			if len(command) == 0 {
				return
			}
			verb := command[0]
			if verb == rejectAt {
				write(fmt.Sprintf("%d controlled failure", code))
				continue
			}
			switch verb {
			case "EHLO":
				write("250-localhost")
				if security == "starttls" {
					write("250-STARTTLS")
				}
				write("250 AUTH PLAIN")
			case "HELO":
				write("250 localhost")
			case "STARTTLS":
				write("220 start TLS")
				conn = tls.Server(conn, tlsCfg)
				reader = bufio.NewReader(conn)
			case "AUTH":
				write("235 authenticated")
			case "MAIL", "RCPT", "RSET":
				write("250 accepted")
			case "DATA":
				write("354 continue")
				for {
					l, e := reader.ReadString('\n')
					if e != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
				}
				if rejectAt == "END" {
					write(fmt.Sprintf("%d controlled DATA failure", code))
				} else {
					write("250 queued")
				}
			case "QUIT":
				return // Deliberately drop QUIT after successful DATA acceptance.
			default:
				write("500 unsupported")
			}
		}
	}()
	return s, wg
}
func TestControlledSMTPDelivery(t *testing.T) {
	for _, security := range []string{"tls", "starttls"} {
		t.Run(security, func(t *testing.T) {
			s, wg := smtpFixture(t, security, "", 0, false)
			if e := s.Send(context.Background(), Message{To: []string{"customer@example.test"}, Subject: "test", Text: "body"}); e != nil {
				t.Fatal(e)
			}
			wg.Wait()
		})
	}
	for _, test := range []struct {
		name, stage string
		code        int
		permanent   bool
	}{{"credentials", "AUTH", 535, true}, {"recipient", "RCPT", 550, true}, {"temporary", "RCPT", 451, false}, {"data permanent", "END", 554, true}, {"data temporary", "END", 451, false}} {
		t.Run(test.name, func(t *testing.T) {
			s, wg := smtpFixture(t, "tls", test.stage, test.code, false)
			e := s.Send(context.Background(), Message{To: []string{"customer@example.test"}})
			if e == nil || IsPermanent(e) != test.permanent {
				t.Fatalf("classification: %v", e)
			}
			wg.Wait()
		})
	}
	t.Run("untrusted certificate", func(t *testing.T) {
		s, wg := smtpFixture(t, "tls", "", 0, false)
		s.TLSConfig = nil
		e := s.Send(context.Background(), Message{To: []string{"customer@example.test"}})
		if !IsPermanent(e) {
			t.Fatal("untrusted certificate accepted or retryable", e)
		}
		wg.Wait()
	})
	t.Run("timeout", func(t *testing.T) {
		s, wg := smtpFixture(t, "none", "", 0, true)
		s.Timeout = 40 * time.Millisecond
		started := time.Now()
		e := s.Send(context.Background(), Message{To: []string{"customer@example.test"}})
		if e == nil || IsPermanent(e) || time.Since(started) > time.Second {
			t.Fatal("unbounded or misclassified timeout", e)
		}
		wg.Wait()
	})
	t.Run("connection refused", func(t *testing.T) {
		s, _ := smtpFixture(t, "none", "", 0, false)
		s.Port = 1
		e := s.Send(context.Background(), Message{To: []string{"customer@example.test"}})
		if e == nil || IsPermanent(e) {
			t.Fatal(e)
		}
	})
	t.Run("invalid address", func(t *testing.T) {
		s := SMTPSender{Host: "localhost", Port: 25, From: "sender@example.test", Security: "none"}
		if e := s.Send(context.Background(), Message{To: []string{"bad\r\nRCPT TO:injected"}}); !IsPermanent(e) {
			t.Fatal(e)
		}
	})
}
