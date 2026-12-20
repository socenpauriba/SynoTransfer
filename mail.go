package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"html/template"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	Kind, Link, To, Language, Title, URL, Code, File, Receipt, Intro string
	Total, Saved, Pending                                            int
	Request                                                          bool
	Expires                                                          *time.Time
	Brand                                                            Brand
}
type rendered struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

func (a *app) localMail() bool {
	return loopback(a.cfg.Private) && loopback(a.cfg.Public) && strings.HasPrefix(a.cfg.PublicURL, "http:") && strings.HasPrefix(a.cfg.panelOrigin(), "http:")
}

func (a *app) providers() []string {
	out := []string{"capture"}
	if validEmail(a.cfg.Mail.From) {
		s := a.cfg.Mail.SMTP
		if s.Host != "" && s.Port > 0 && s.Port < 65536 && (s.TLS == "tls" || s.TLS == "starttls") {
			out = append(out, "smtp")
		}
		if a.cfg.Mail.SES.CredentialsFile != "" && regionPattern.MatchString(a.cfg.Mail.SES.Region) {
			out = append(out, "ses")
		}
	}
	return out
}
func (a *app) queueMessage(ctx context.Context, d dbOps, dedupe, provider string, m Message) error {
	if !slices.Contains(a.providers(), provider) || !validEmail(m.To) || !a.hasLang(m.Language) {
		return invalid
	}
	key := id()
	box := a.vault.seal("mail:"+key, []byte(toJSON(m)))
	_, e := d.ExecContext(ctx, `INSERT INTO outbox(id,dedupe,link,kind,payload,provider) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(dedupe) DO NOTHING`,
		key, signed(a.vault.signing, dedupe), m.Link, m.Kind, box, provider)
	return e
}
func (a *app) invite(ctx context.Context, d dbOps, l Link, provider string) error {
	for _, to := range l.Opt.Emails {
		e := a.queueMessage(ctx, d, "invite:"+l.ID+":"+to, provider, Message{Kind: "invite", Link: l.ID, To: to, Language: l.Opt.Language, Title: l.Opt.Title,
			URL: a.linkURL(l), Brand: l.Opt.Brand, Intro: l.Opt.Message, Request: l.Kind == "request", Expires: l.Expires})
		if e != nil {
			return e
		}
	}
	return nil
}
func (a *app) notice(ctx context.Context, d dbOps, l Link, recipient, kind, key, provider string) error {
	member, ok := a.member(recipient)
	if !ok || member.Email == "" {
		return nil
	}
	var lang string
	var notify bool
	if e := d.QueryRowContext(ctx, "SELECT language,notify FROM members WHERE name=$1", recipient).Scan(&lang, &notify); e != nil {
		return e
	}
	if kind == "download" {
		if !notify {
			return nil
		}
		lang = l.Opt.Language
	}
	if kind == "pending" && recipient == l.Owner && l.Opt.Notify && notify {
		// An owner who is also an admin gets the incident in the batch summary.
		return nil
	}
	notice := Message{Kind: kind, Link: l.ID, To: member.Email, Language: lang,
		Title: l.Opt.Title, URL: a.cfg.panelOrigin() + "/#links/" + l.ID, Brand: l.Opt.Brand}
	if kind == "pending" || kind == "warning" {
		// A site administrator might lack access at the destination. Refer
		// them to the permission-filtered queue without disclosing metadata.
		notice.Title, notice.URL = "", a.cfg.panelOrigin()+"/#admin/pendingFiles"
		var settings Settings
		var raw []byte
		if e := d.QueryRowContext(ctx, "SELECT config FROM settings WHERE singleton").Scan(&raw); e != nil {
			return e
		}
		if e := json.Unmarshal(raw, &settings); e != nil {
			return e
		}
		notice.Brand = settings.Brand
	}
	return a.queueMessage(ctx, d, kind+":"+key+":"+recipient, provider, notice)
}

// A batch is immutable once registered. Claim its summary and enqueue the
// message in the same transaction. The maintenance pass retries on failure.
const completeBatch = `b.summary_due AND NOT EXISTS (
 SELECT 1 FROM files f WHERE f.batch=b.id AND f.state IN ('uploading','verifying','delivering'))`

func (a *app) batchNotice(ctx context.Context, batch string) error {
	queued := false
	err := transact(ctx, a.db, func(tx *sql.Tx) error {
		// Freeze the counts at the same instant as the claim. A concurrent
		// retry must not be reported as a failed file.
		var msg Message
		e := tx.QueryRowContext(ctx, `WITH claimed AS (
 UPDATE batches b SET summary_due=false WHERE b.id=$1 AND `+completeBatch+` RETURNING id,link)
 SELECT c.link,count(*),count(*) FILTER(WHERE f.state='saved'),
 count(*) FILTER(WHERE f.state IN ('pending','uncertain'))
 FROM claimed c JOIN files f ON f.batch=c.id AND f.link=c.link GROUP BY c.link`, batch).
			Scan(&msg.Link, &msg.Total, &msg.Saved, &msg.Pending)
		if errors.Is(e, sql.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		l, e := getLink(ctx, tx, msg.Link, false)
		if e != nil {
			return e
		}
		owner, ok := a.member(l.Owner)
		if !ok || owner.Email == "" || l.Kind != "request" || !l.Opt.Notify {
			return nil
		}
		msg.Kind, msg.To, msg.Title, msg.Brand = "received", owner.Email, l.Opt.Title, l.Opt.Brand
		msg.URL = a.cfg.panelOrigin() + "/#links/" + l.ID + "/" + batch
		var provider string
		var notify bool
		if e = tx.QueryRowContext(ctx, `SELECT language,notify,config->>'provider' FROM members,settings WHERE name=$1 AND singleton`, l.Owner).Scan(&msg.Language, &notify, &provider); e != nil || !notify {
			return e
		}
		queued = true
		return a.queueMessage(ctx, tx, "received:"+batch+":"+l.Owner, provider, msg)
	})
	if err == nil && queued {
		wake(a.mailWake)
	}
	return err
}

func (a *app) retryBatchNotices(ctx context.Context) error {
	rows, e := a.db.QueryContext(ctx, "SELECT b.id FROM batches b WHERE "+completeBatch+" ORDER BY b.created LIMIT 500")
	if e != nil {
		return e
	}
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	var first error
	for _, id := range ids {
		if e = a.batchNotice(ctx, id); e != nil && first == nil {
			first = e
		}
	}
	return first
}

func (a *app) fileNotice(ctx context.Context, f File) {
	l, e := getLink(ctx, a.db, f.Link, false)
	if e != nil {
		return
	}
	s, _, e := a.settings(ctx)
	if e != nil {
		return
	}
	_ = transact(ctx, a.db, func(tx *sql.Tx) error {
		switch f.State {
		case "saved":
			// Only send automatic receipts to a verified visitor. Unverified addresses
			// are user input, not authorization to send third-party mail.
			if l.Opt.Receipt && l.Opt.Protection == "email" {
				var addr string
				if e := tx.QueryRowContext(ctx, "SELECT fields->>'email' FROM batches WHERE id=$1", f.Batch).Scan(&addr); e != nil {
					return e
				}
				if slices.Contains(l.Opt.Emails, addr) {
					err := a.queueMessage(ctx, tx, "saved:"+f.ID, s.Provider, Message{Kind: "saved", Link: l.ID, To: addr, Language: l.Opt.Language,
						Brand: l.Opt.Brand, File: f.Name, Receipt: f.Receipt})
					if err != nil {
						return err
					}
				}
			}
		case "pending", "uncertain":
			for user, m := range a.cfg.Team {
				if m.Admin {
					if err := a.notice(ctx, tx, l, user, "pending", f.Batch, s.Provider); err != nil {
						return err
					}
				}
			}
		}
		_, e := tx.ExecContext(ctx, "UPDATE files SET notified=true WHERE id=$1 AND state=$2", f.ID, f.State)
		return e
	})
	wake(a.mailWake)
}
func (a *app) warn(ctx context.Context, f File) error {
	l, e := getLink(ctx, a.db, f.Link, false)
	if e != nil {
		return e
	}
	s, _, e := a.settings(ctx)
	if e != nil {
		return e
	}
	return transact(ctx, a.db, func(tx *sql.Tx) error {
		for user, m := range a.cfg.Team {
			if m.Admin {
				if err := a.notice(ctx, tx, l, user, "warning", f.ID, s.Provider); err != nil {
					return err
				}
			}
		}
		return event(ctx, tx, "", "retention_warning", l.ID, f.ID, 0, "")
	})
}
func (a *app) downloadNotice(ctx context.Context, l Link, key, visitor string) {
	s, _, e := a.settings(ctx)
	if e != nil {
		return
	}
	a.notice(ctx, a.db, l, l.Owner, "download", l.ID+":"+visitor+":"+key, s.Provider)
	wake(a.mailWake)
}
func inkColor(accent string) string {
	if !colorPattern.MatchString(accent) {
		return "#ffffff"
	}
	channel := func(index int) float64 {
		v, _ := strconv.ParseUint(accent[index:index+2], 16, 8)
		level := float64(v) / 255
		if level <= 0.04045 {
			return level / 12.92
		}
		return math.Pow((level+0.055)/1.055, 2.4)
	}
	if 0.2126*channel(1)+0.7152*channel(3)+0.0722*channel(5) > 0.179 {
		return "#000000"
	}
	return "#ffffff"
}

func (a *app) render(m Message) rendered {
	vars := map[string]string{"title": m.Title, "brand": m.Brand.Name, "file": m.File, "receipt": m.Receipt, "code": m.Code}
	tr := func(k string) string { return a.tr(m.Language, k, vars) }
	subject := tr(m.Kind + "_subject")
	body := tr(m.Kind + "_text")
	if m.Kind == "invite" {
		if m.Request {
			subject = tr("invitation_request")
			body = tr("request_text")
		}
		if m.Brand.Subject != "" {
			subject = m.Brand.Subject
		}
		if m.Brand.Body != "" {
			body = m.Brand.Body
		}
	}
	button := tr("mail_action")
	if m.Kind == "received" && m.Total > 0 {
		vars["total"], vars["saved"] = strconv.Itoa(m.Total), strconv.Itoa(m.Saved)
		vars["pending"], vars["failed"] = strconv.Itoa(m.Pending), strconv.Itoa(m.Total-m.Saved-m.Pending)
		subject = tr("deliverySubject")
		body = tr("deliverySaved")
		if m.Pending > 0 {
			body += "\n" + tr("deliveryPending")
		}
		if m.Total > m.Saved+m.Pending {
			body += "\n" + tr("deliveryFailed")
		}
		button = tr("deliveryView")
	}
	if m.Brand.Button != "" && m.Kind == "invite" {
		button = m.Brand.Button
	}
	esc := template.HTMLEscapeString
	color := m.Brand.Accent
	if !colorPattern.MatchString(color) {
		color = "#164f42"
	}
	background := m.Brand.Background
	if !colorPattern.MatchString(background) {
		background = "#edf2ed"
	}
	font := "Arial,sans-serif"
	switch m.Brand.Font {
	case "serif":
		font = "Georgia,serif"
	case "mono":
		font = "monospace"
	}
	var html strings.Builder
	html.WriteString(`<!doctype html><html lang="` + esc(m.Language) + `"><body style="margin:0;padding:24px 12px;font:16px/1.5 ` + font + `;color:#14251e;background-color:` + background + `"><main style="max-width:560px;margin:0 auto;padding:28px;background-color:#ffffff;border-radius:8px;overflow-wrap:anywhere">`)
	if m.Brand.Logo != "" && m.Kind == "invite" {
		html.WriteString(`<img style="display:block;max-height:72px;width:auto;max-width:160px;margin-bottom:12px" alt="" src="` + esc(a.cfg.PublicURL+"/api/media/"+m.Brand.Logo) + `">`)
	}
	html.WriteString(`<strong style="color:#14251e">` + esc(m.Brand.Name) + "</strong>")
	lines := []string{m.Brand.Name}
	if m.Title != "" {
		lines = append(lines, m.Title)
		html.WriteString("<h1>" + esc(m.Title) + "</h1>")
	}
	for _, p := range []string{body, m.Intro} {
		if p != "" {
			lines = append(lines, p)
			html.WriteString("<p>" + strings.ReplaceAll(esc(p), "\n", "<br>") + "</p>")
		}
	}
	if m.URL != "" {
		lines = append(lines, button+"\n"+m.URL)
		html.WriteString(`<p><a style="display:inline-block;padding:12px 20px;border-radius:8px;text-decoration:none;background-color:` + color + `;color:` + inkColor(color) + `;font-weight:700" href="` + esc(m.URL) + `">` + esc(button) + "</a></p>")
	}
	if m.Expires != nil {
		vars["date"] = m.Expires.UTC().Format("2006-01-02 15:04 UTC")
		lines = append(lines, tr("mail_until"))
		html.WriteString("<p>" + esc(tr("mail_until")) + "</p>")
	} else if m.Kind == "invite" {
		lines = append(lines, tr("never"))
		html.WriteString("<p>" + esc(tr("never")) + "</p>")
	}
	if m.Brand.Footer != "" {
		lines = append(lines, m.Brand.Footer)
		html.WriteString(`<p style="font-size:14px;color:#41594e">` + strings.ReplaceAll(esc(m.Brand.Footer), "\n", "<br>") + "</p>")
	}
	html.WriteString("</main></body></html>")
	subject = strings.NewReplacer("\n", " ", "\r", " ").Replace(subject)
	return rendered{m.To, subject, strings.Join(lines, "\n\n"), html.String()}
}
func (a *app) mailWorker(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		if e := a.sendOne(ctx); e != nil {
			select {
			case <-a.mailWake:
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}
}
func (a *app) sendOne(ctx context.Context) error {
	if !a.updates.begin() {
		return sql.ErrNoRows
	}
	defer a.updates.end()
	var key, box, provider string
	var created time.Time
	var tries int
	err := a.db.QueryRowContext(ctx, `UPDATE outbox SET status='sending',attempts=attempts+1,changed=now() WHERE id=(
 SELECT id FROM outbox WHERE status='queued' AND available<=now() ORDER BY created FOR UPDATE SKIP LOCKED LIMIT 1)
 RETURNING id,payload,provider,created,attempts`).Scan(&key, &box, &provider, &created, &tries)
	if err != nil {
		return err
	}
	status := "failed"
	result := ""
	var m Message
	data, e := a.vault.open("mail:"+key, box)
	if e == nil && json.Unmarshal(data, &m) == nil {
		expired := m.Kind == "code" && time.Since(created) > 10*time.Minute
		if m.Kind == "code" || m.Kind == "invite" {
			l, err := getLink(ctx, a.db, m.Link, false)
			expired = expired || err != nil || !a.linkOK(ctx, l)
			if m.Kind == "invite" {
				m.Expires = l.Expires
			}
		}
		if expired {
			status = "expired"
		} else {
			req, cancel := context.WithTimeout(ctx, 25*time.Second)
			result, e = a.sendMail(req, provider, m)
			cancel()
			switch {
			case e == nil && provider == "capture":
				status = "captured"
			case e == nil:
				status = "accepted"
			case errors.Is(e, uncertainMail):
				status = "uncertain"
			case errors.Is(e, retryMail) && tries < 4:
				status = "queued"
			}
		}
	}
	if status != "queued" && status != "captured" {
		box = ""
	}
	_, err = a.db.ExecContext(ctx, `UPDATE outbox SET status=$1,payload=$2,result=$3,changed=now(),available=now()+$4*interval '1 second' WHERE id=$5`, status, box, result, 15*tries, key)
	return err
}
func testMail(x *request) (any, error) {
	var in struct{ Provider string }
	if x.read(&in) != nil || !slices.Contains(x.providers(), in.Provider) {
		return nil, invalid
	}
	m, _ := x.member(x.user)
	if m.Email == "" {
		return nil, fail(400, "no_address")
	}
	if !x.allowed(x, "test:"+x.user, 10, time.Hour) {
		return nil, fail(429, "busy")
	}
	s, _, e := x.settings(x)
	if e != nil {
		return nil, e
	}
	e = x.queueMessage(x, x.db, "test:"+id(), in.Provider, Message{Kind: "test", To: m.Email, Language: s.Language, Brand: s.Brand})
	if e != nil {
		return nil, e
	}
	wake(x.mailWake)
	return obj{"ok": true}, nil
}
func mailPreview(x *request) (any, error) {
	key := x.r.PathValue("mail")
	if !idPattern.MatchString(key) {
		return nil, notFound
	}
	var box string
	if e := x.db.QueryRowContext(x, `SELECT payload FROM outbox o WHERE o.id=$1 AND provider='capture' AND status='captured' AND payload<>''
 AND (o.link='' OR EXISTS(SELECT 1 FROM links l WHERE l.id=o.link AND l.owner=$2)) AND (o.kind<>'code' OR ($3 AND o.created>now()-interval '10 minutes'))`, key, x.user, x.localMail()).Scan(&box); e != nil {
		return nil, notFound
	}
	data, e := x.vault.open("mail:"+key, box)
	var msg Message
	if e != nil || json.Unmarshal(data, &msg) != nil {
		return nil, notFound
	}
	if msg.Kind == "code" && !x.localMail() {
		return nil, forbidden
	}
	return x.render(msg), nil
}
