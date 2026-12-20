package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This server only accepts a connection on the local loopback. Its certificate
// is trusted only by the client created for this test.
func TestSMTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	cert := srv.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	srv.Close()
	for _, tc := range []struct {
		kind     string
		answer   string
		expected error
	}{
		{"tls", "250 accepted", nil},
		{"starttls", "250 accepted", nil},
		{"starttls", "452 busy", retryMail},
		{"tls", "550 rejected", rejectMail},
		{"tls", "", uncertainMail},
	} {
		t.Run(tc.kind+"-"+tc.answer, func(t *testing.T) {
			ln, e := net.Listen("tcp", "127.0.0.1:0")
			must(t, e)
			defer ln.Close()
			done := make(chan error, 1)
			go func() { done <- localSMTP(ln, cert, tc.kind, tc.answer) }()
			a := app{cfg: fixtureConfig(t)}
			a.cfg.Mail.SMTP.Host = "127.0.0.1"
			a.cfg.Mail.SMTP.Port = ln.Addr().(*net.TCPAddr).Port
			a.cfg.Mail.SMTP.TLS = tc.kind
			a.cfg.Mail.SMTP.User = "sender"
			a.cfg.Mail.SMTP.PasswordFile = secretFile(t, filepath.Join(t.TempDir(), "example"), ticket())
			must(t, a.loadLang())
			msg := a.render(Message{Kind: "invite", To: "reader@example.invalid", Language: "ca", Title: "Mostra", Brand: defaults(a.cfg).Brand, Request: true})
			err := a.smtpWithRoots(t.Context(), msg, roots)
			if !errors.Is(err, tc.expected) {
				t.Errorf("got %v, want %v", err, tc.expected)
			}
			select {
			case err := <-done:
				must(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("SMTP stalled")
			}
		})
	}
}
func localSMTP(ln net.Listener, cert tls.Certificate, mode, answer string) error {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	upgrade := func() {
		conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	}
	if mode == "tls" {
		upgrade()
	}
	send := func(s string) { fmt.Fprint(conn, s+"\r\n") }
	send("220 localhost ESMTP")
	r := bufio.NewReader(conn)
	read := func(prefix string) error {
		line, e := r.ReadString('\n')
		if e != nil {
			return e
		}
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("expected %s", prefix)
		}
		return nil
	}
	if e := read("EHLO "); e != nil {
		return e
	}
	if mode == "starttls" {
		send("250-localhost\r\n250 STARTTLS")
		if e := read("STARTTLS"); e != nil {
			return e
		}
		send("220 upgrade")
		upgrade()
		r = bufio.NewReader(conn)
		if e := read("EHLO "); e != nil {
			return e
		}
	}
	send("250-localhost\r\n250 AUTH PLAIN")
	if e := read("AUTH PLAIN "); e != nil {
		return e
	}
	send("235 ok")
	if e := read("MAIL FROM:<service@example.invalid>"); e != nil {
		return e
	}
	send("250 ok")
	if e := read("RCPT TO:<reader@example.invalid>"); e != nil {
		return e
	}
	send("250 ok")
	if e := read("DATA"); e != nil {
		return e
	}
	send("354 ready")
	var data strings.Builder
	for data.Len() < 100000 {
		line, e := r.ReadString('\n')
		if e != nil {
			return e
		}
		if line == ".\r\n" {
			break
		}
		data.WriteString(line)
	}
	for _, part := range []string{"MIME-Version: 1.0", "multipart/alternative", "text/html", "text/plain", "Mostra", "SynoTransfer"} {
		if !strings.Contains(data.String(), part) {
			return fmt.Errorf("missing MIME section %q", part)
		}
	}
	if answer == "" {
		return nil
	}
	send(answer)
	if strings.HasPrefix(answer, "250") {
		if err := read("QUIT"); err != nil {
			return err
		}
		send("221 bye")
	}
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func TestSES(t *testing.T) {
	a := app{cfg: fixtureConfig(t)}
	a.cfg.Mail.SES.Region = "eu-west-1"
	key := filepath.Join(t.TempDir(), "local")
	must(t, os.WriteFile(key, []byte(toJSON(obj{"AccessKeyID": "unit-test", "SecretAccessKey": ticket(), "SessionToken": "fixture-session"})), 0600))
	a.cfg.Mail.SES.CredentialsFile = key
	msg := rendered{To: "recipient@example.invalid", Subject: "Una sol·licitud", Text: "Lliurament", HTML: "<p>Lliurament</p>"}
	for _, tc := range []struct {
		code     int
		body     string
		expected error
	}{
		{0, "", uncertainMail}, {200, `{"MessageId":"captured-id"}`, nil}, {200, "{}", uncertainMail}, {403, "", rejectMail}, {429, "", retryMail}, {503, "", uncertainMail},
	} {
		got, err := a.sesSend(t.Context(), msg, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != "https://email.eu-west-1.amazonaws.com/v2/email/outbound-emails" || !strings.Contains(r.Header.Get("Authorization"), "/eu-west-1/ses/aws4_request") || r.Header.Get("X-Amz-Security-Token") != "fixture-session" {
				t.Fatal("unsigned or misdirected SES request")
			}
			defer r.Body.Close()
			var body struct {
				FromEmailAddress string
				Destination      struct{ ToAddresses []string }
				Content          struct {
					Simple struct {
						Subject struct{ Data, Charset string }
						Body    struct{ Text, Html struct{ Data string } }
					}
				}
			}
			must(t, json.NewDecoder(r.Body).Decode(&body))
			if body.FromEmailAddress != a.cfg.Mail.From || len(body.Destination.ToAddresses) != 1 || body.Destination.ToAddresses[0] != msg.To || body.Content.Simple.Subject.Charset != "UTF-8" || body.Content.Simple.Subject.Data != msg.Subject || body.Content.Simple.Body.Text.Data != msg.Text || body.Content.Simple.Body.Html.Data != msg.HTML {
				t.Fatal("invalid SES payload")
			}
			if tc.code == 0 {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if !errors.Is(err, tc.expected) || err == nil && got != "captured-id" {
			t.Fatalf("status %d returned %v", tc.code, err)
		}
	}
}
func TestOutbox(t *testing.T) {
	a := integration(t)
	a.cfg.Mail.SES.Region = "eu-west-1"
	a.cfg.Mail.SES.CredentialsFile = "unused"
	msg := Message{To: "person@example.invalid", Kind: "test", Language: "en", Brand: defaults(a.cfg).Brand}
	calls := 0
	a.sendMail = func(context.Context, string, Message) (string, error) {
		calls++
		if calls == 1 {
			return "", retryMail
		}
		return "", uncertainMail
	}
	for i := 0; i < 2; i++ {
		must(t, a.queueMessage(t.Context(), a.db, "test", "ses", msg))
	}
	must(t, a.sendOne(t.Context()))
	execSQL(t, a, "UPDATE outbox SET available=now()")
	must(t, a.sendOne(t.Context()))
	if !errors.Is(a.sendOne(t.Context()), sql.ErrNoRows) || calls != 2 || countRows(t, a, "SELECT count(*) FROM outbox WHERE status='uncertain' AND payload=''") != 1 {
		t.Fatal("unexpected repeat after ambiguous result")
	}
}
