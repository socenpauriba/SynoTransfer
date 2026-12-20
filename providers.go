package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

var (
	regionPattern = regexp.MustCompile(`^[a-z]{2}(-gov)?-[a-z]+-[0-9]$`)
	uncertainMail = errors.New("mail_result_unknown")
	retryMail     = errors.New("mail_not_submitted")
	rejectMail    = errors.New("mail_rejected")
)

func (a *app) dispatch(ctx context.Context, provider string, m Message) (string, error) {
	rendered := a.render(m)
	switch provider {
	case "capture":
		return "", nil
	case "smtp":
		return "", a.smtpSend(ctx, rendered)
	case "ses":
		return a.sesSend(ctx, rendered, http.DefaultTransport)
	default:
		return "", rejectMail
	}
}
func makeMIME(from string, msg rendered) []byte {
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		from, msg.To, time.Now().Format(time.RFC1123Z), id(), strings.SplitN(from, "@", 2)[1], mime.QEncoding.Encode("utf-8", msg.Subject), writer.Boundary())
	for _, part := range [][2]string{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		dest, _ := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {part[0] + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		qp := quotedprintable.NewWriter(dest)
		io.WriteString(qp, part[1])
		qp.Close()
	}
	writer.Close()
	return b.Bytes()
}
func (a *app) smtpSend(ctx context.Context, msg rendered) error {
	return a.smtpWithRoots(ctx, msg, nil)
}
func (a *app) smtpWithRoots(ctx context.Context, msg rendered, roots *x509.CertPool) error {
	c := a.cfg.Mail.SMTP
	if !validEmail(msg.To) || !validEmail(a.cfg.Mail.From) {
		return rejectMail
	}
	conf := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12, RootCAs: roots}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var e error
	if c.TLS == "tls" {
		conn, e = (&tls.Dialer{NetDialer: &dialer, Config: conf}).DialContext(ctx, "tcp", addr)
	} else if c.TLS == "starttls" {
		conn, e = dialer.DialContext(ctx, "tcp", addr)
	} else {
		return rejectMail
	}
	if e != nil {
		return retryMail
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, e := smtp.NewClient(conn, c.Host)
	if e != nil {
		return retryMail
	}
	defer client.Close()
	if c.TLS == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return rejectMail
		}
		if e = client.StartTLS(conf); e != nil {
			return rejectMail
		}
	}
	if c.User != "" {
		pass, e := readSecret(c.PasswordFile)
		if e != nil {
			return rejectMail
		}
		if e = client.Auth(smtp.PlainAuth("", c.User, pass, c.Host)); e != nil {
			return rejectMail
		}
	}
	if err := client.Mail(a.cfg.Mail.From); err != nil {
		return smtpRefusal(err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return smtpRefusal(err)
	}
	w, e := client.Data()
	if e != nil {
		return smtpRefusal(e)
	}
	if _, e = w.Write(makeMIME(a.cfg.Mail.From, msg)); e != nil {
		return uncertainMail
	}
	if e = w.Close(); e != nil {
		var smtpErr *textproto.Error
		if errors.As(e, &smtpErr) {
			if smtpErr.Code/100 == 4 {
				return retryMail
			}
			return rejectMail
		}
		return uncertainMail
	}
	client.Quit()
	return nil
}

// Before the DATA stream a network error cannot have submitted this message.
func smtpRefusal(err error) error {
	var smtpErr *textproto.Error
	if errors.As(err, &smtpErr) && smtpErr.Code/100 == 5 {
		return rejectMail
	}
	return retryMail
}

func (a *app) sesSend(ctx context.Context, msg rendered, rt http.RoundTripper) (string, error) {
	c := a.cfg.Mail.SES
	if !regionPattern.MatchString(c.Region) || !validEmail(msg.To) || !validEmail(a.cfg.Mail.From) {
		return "", rejectMail
	}
	var creds aws.Credentials
	raw, e := readSecret(c.CredentialsFile)
	if e != nil || json.Unmarshal([]byte(raw), &creds) != nil || creds.AccessKeyID == "" || creds.SecretAccessKey == "" {
		return "", rejectMail
	}
	part := func(s string) obj { return obj{"Charset": "UTF-8", "Data": s} }
	body := toJSON(obj{"FromEmailAddress": a.cfg.Mail.From, "Destination": obj{"ToAddresses": []string{msg.To}},
		"Content": obj{"Simple": obj{"Subject": part(msg.Subject), "Body": obj{"Text": part(msg.Text), "Html": part(msg.HTML)}}}})
	endpoint := "https://email." + c.Region + ".amazonaws.com/v2/email/outbound-emails"
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(body))
	if e != nil {
		return "", rejectMail
	}
	req.Header.Set("Content-Type", "application/json")
	if e = v4.NewSigner().SignHTTP(ctx, creds, req, sha(body), "ses", c.Region, time.Now().UTC()); e != nil {
		return "", rejectMail
	}
	res, e := rt.RoundTrip(req)
	if e != nil {
		return "", uncertainMail
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		return "", retryMail
	}
	if res.StatusCode >= 500 {
		return "", uncertainMail
	}
	if res.StatusCode != 200 {
		return "", rejectMail
	}
	var out struct {
		MessageID string `json:"MessageId"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 32768)).Decode(&out) != nil || out.MessageID == "" {
		return "", uncertainMail
	}
	return out.MessageID, nil
}
