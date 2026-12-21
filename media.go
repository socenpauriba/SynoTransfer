package main

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"time"
)

func putImage(x *request) (any, error) {
	if !x.allowed(x, "media:"+x.user, 60, 3600*1e9) {
		return nil, fail(429, "busy")
	}
	// Bound simultaneous reads and decoded pixel buffers independently of
	// the file-transfer limit. Decode can take far more space than the input.
	select {
	case x.mediaSlots <- struct{}{}:
		defer func() { <-x.mediaSlots }()
	default:
		return nil, fail(429, "busy")
	}
	raw, e := io.ReadAll(io.LimitReader(x.r.Body, (4<<20)+1))
	if e != nil || len(raw) > 4<<20 {
		return nil, fail(413, "image_limit")
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 6000000 || (format != "jpeg" && format != "png") {
		return nil, fail(400, "image_limit")
	}
	img, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, invalid
	}
	var dest bytes.Buffer
	if format == "png" {
		e = png.Encode(&dest, img)
	} else {
		e = jpeg.Encode(&dest, img, &jpeg.Options{Quality: 89})
	}
	if e != nil || dest.Len() > 5<<20 {
		return nil, fail(413, "image_limit")
	}
	key := id()
	// mediaSlots admits one upload at a time, so the total cannot be exceeded.
	r, e := x.db.ExecContext(x, `INSERT INTO media(id,creator,content,kind) SELECT $1,$2,$3,$4
 WHERE (SELECT COALESCE(sum(octet_length(content)),0) FROM media WHERE creator=$2)+octet_length($3::bytea)<=$5`, key, x.user, dest.Bytes(), "image/"+format, mediaQuota)
	if e != nil {
		return nil, e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return nil, fail(413, "image_quota")
	}
	return obj{"id": key}, nil
}

const mediaQuota = 200 << 20

// Forms upload an image before they are saved. Keep it for a day, then drop it
// unless the installation or any link, whatever its state, refers to it.
func (a *app) cleanMedia(ctx context.Context) error {
	if !a.allowed(ctx, "clean-media", 1, time.Hour) {
		return nil
	}
	_, e := a.db.ExecContext(ctx, `WITH used AS (
 SELECT options->'brand' AS brand FROM links UNION ALL SELECT config->'brand' FROM settings)
 DELETE FROM media WHERE created<now()-interval '1 day' AND id NOT IN (
 SELECT COALESCE(brand->>'logo','') FROM used UNION SELECT COALESCE(brand->>'art','') FROM used)`)
	return e
}
func (a *app) memberImage(ctx context.Context, key, user string) bool {
	var ok bool
	err := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media WHERE id=$1 AND creator=$2) OR EXISTS(SELECT 1 FROM links WHERE owner=$2 AND (options->'brand'->>'logo'=$1 OR options->'brand'->>'art'=$1))`, key, user).Scan(&ok)
	return err == nil && ok
}

func (a *app) canUseBrand(ctx context.Context, b, defaultBrand Brand, user string) bool {
	for _, media := range []string{b.Logo, b.Art} {
		if media == "" || media == defaultBrand.Logo || media == defaultBrand.Art {
			continue
		}
		if !a.memberImage(ctx, media, user) {
			return false
		}
	}
	return true
}
func getImage(x *request) (any, error) {
	key := x.r.PathValue("media")
	if !idPattern.MatchString(key) {
		return nil, notFound
	}
	var raw []byte
	var mime string
	if x.public {
		// Only installation branding and active links can serve a public image.
		var visible bool
		e := x.db.QueryRowContext(x, `SELECT EXISTS(SELECT 1 FROM links WHERE state='active' AND (expires>now() OR expires IS NULL)
  AND (options->'brand'->>'logo'=$1 OR options->'brand'->>'art'=$1))
    OR EXISTS(SELECT 1 FROM settings WHERE config->'brand'->>'logo'=$1 OR config->'brand'->>'art'=$1)`, key).Scan(&visible)
		if e != nil || !visible {
			return nil, notFound
		}
	} else {
		s, _, e := x.settings(x)
		if e != nil {
			return nil, e
		}
		if s.Brand.Logo != key && s.Brand.Art != key {
			if e = x.authenticate(); e != nil {
				return nil, notFound
			}
			if !x.memberImage(x, key, x.user) {
				return nil, notFound
			}
		}
	}
	if e := x.db.QueryRowContext(x, "SELECT content,kind FROM media WHERE id=$1", key).Scan(&raw, &mime); e != nil {
		return nil, notFound
	}
	if mime != "image/jpeg" && mime != "image/png" {
		return nil, notFound
	}
	x.w.Header().Set("Content-Type", mime)
	x.w.WriteHeader(http.StatusOK)
	x.w.Write(raw)
	return nil, nil
}
