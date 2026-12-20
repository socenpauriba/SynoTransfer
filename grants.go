package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"synotransfer/internal/nas"
)

// Only published requests and shares can outlive the ordinary grant. Check
// the current link and protection policy in the same snapshot as the grant.
// The permanent option controls new lifetimes, not previously issued links.
const renewableLinks = ` FROM links l JOIN settings s ON s.singleton
 WHERE l.owner=m.name AND m.factor<>'' AND l.state='active' AND l.expires IS NULL
 AND l.options->>'days'='0' AND l.kind IN ('request','share')
 AND (s.config->'policies'->l.kind->'allowed') ? (l.options->>'protection') `

func (a *app) openGrant(user, box string) (nas.Grant, error) {
	data, err := a.vault.open("grant:"+user, box)
	var g nas.Grant
	if err != nil || json.Unmarshal(data, &g) != nil || g.User != user || g.ID == "" {
		return nas.Grant{}, nas.Expired
	}
	return g, nil
}

func (a *app) grant(ctx context.Context, user string) (nas.Grant, error) {
	return a.scopedGrant(ctx, user, nil)
}

// A retained File Station session must never reopen the dashboard, browsing,
// new link creation, administrative approval or access through a dated link.
func (a *app) scopedGrant(ctx context.Context, user string, scope *Link) (nas.Grant, error) {
	member, ok := a.member(user)
	if !ok {
		return nas.Grant{}, nas.Denied
	}
	var box string
	var current bool
	query := `SELECT grant_box,valid_until>now() FROM members m WHERE name=$1 AND grant_box<>'' AND (valid_until>now()`
	args := []any{user}
	if scope != nil && scope.Owner == user && scope.live() && scope.Expires == nil && scope.Opt.Days == 0 &&
		(scope.Kind == "request" || scope.Kind == "share" && member.Publish) {
		query += ` OR EXISTS (SELECT 1` + renewableLinks + `AND l.id=$2 AND l.kind=$3)`
		args = append(args, scope.ID, scope.Kind)
	}
	err := a.db.QueryRowContext(ctx, query+")", args...).Scan(&box, &current)
	if errors.Is(err, sql.ErrNoRows) {
		return nas.Grant{}, nas.Expired
	}
	if err != nil {
		return nas.Grant{}, err
	}
	g, err := a.openGrant(user, box)
	if err != nil || current {
		return g, err
	}
	// A maintenance tick is never proof of access. DSM must accept the
	// session now, then the caller checks the specific file or folder.
	if err = a.store.Validate(ctx, g); err != nil {
		return nas.Grant{}, err
	}
	return g, nil
}

// Check each eligible session once per sweep, independently of visitor traffic.
// Never move valid_until. Transient errors cannot grant access or destroy a
// session that DSM may still accept when connectivity returns.
func (a *app) maintainGrants(ctx context.Context) error {
	rows, err := a.db.QueryContext(ctx, `SELECT name,grant_box,valid_until<=now(),
 EXISTS(SELECT 1`+renewableLinks+`AND l.kind='request'),
 EXISTS(SELECT 1`+renewableLinks+`AND l.kind='share')
 FROM members m WHERE grant_box<>''`)
	if err != nil {
		return err
	}
	type candidate struct {
		user, box               string
		expired, request, share bool
	}
	var list []candidate
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.user, &c.box, &c.expired, &c.request, &c.share); err != nil {
			rows.Close()
			return err
		}
		list = append(list, c)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, c := range list {
		m, enabled := a.member(c.user)
		renew := enabled && (c.request || c.share && m.Publish)
		if enabled && !renew && !c.expired {
			continue
		}
		g, e := a.openGrant(c.user, c.box)
		if renew && e == nil {
			check, cancel := context.WithTimeout(ctx, 6*time.Second)
			e = a.store.Validate(check, g)
			cancel()
			if !errors.Is(e, nas.Expired) && !errors.Is(e, nas.Denied) {
				continue
			}
		}
		// A successful sign-in may have installed a different session while
		// DSM was responding. Retire only the exact grant we examined.
		res, e := a.db.ExecContext(ctx, `UPDATE members SET grant_box='',valid_until=LEAST(valid_until,now()) WHERE name=$1 AND grant_box=$2`, c.user, c.box)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 1 && g.ID != "" {
			closeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			a.store.Logout(closeCtx, g)
			cancel()
		}
	}
	return nil
}

// Only the owner's completed second factor can resume an unattempted
// permanent delivery. The worker rechecks the folder, both ACLs and digest.
func resumeDeliveries(ctx context.Context, tx *sql.Tx, owner string) error {
	_, err := tx.ExecContext(ctx, `UPDATE files f SET state='verifying',reason='',retry_at=now(),
 changed=now(),retries=0,notified=false,warned=NULL,pending_since=NULL
 FROM members m WHERE m.name=$1 AND m.grant_box<>'' AND m.valid_until>now()
 AND f.state='pending' AND f.reason='grant_expired' AND f.position=f.size AND f.approver=''
 AND NOT f.attempted AND NOT f.purged AND f.lease_until IS NULL
 AND EXISTS (SELECT 1`+renewableLinks+`AND l.kind='request' AND l.id=f.link)`, owner)
	return err
}
