package pipeline

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"strings"
)

type listing struct {
	Truncated bool     `xml:"IsTruncated"`
	Next      string   `xml:"NextContinuationToken"`
	Keys      []string `xml:"Contents>Key"`
}

func checkKeys(expected map[string]bool, keys []string) error {
	seen := make(map[string]bool)
	for _, key := range keys {
		if seen[key] || !expected[key] {
			return fmt.Errorf("duplicate or unexpected object %q", key)
		}
		seen[key] = true
	}
	for key := range expected {
		if !seen[key] {
			return fmt.Errorf("missing object %q", key)
		}
	}
	return nil
}

func objectKeys(ctx context.Context, id string) ([]string, error) {
	var keys []string
	params := url.Values{"list-type": {"2"}, "prefix": {id}}
	for {
		var b bytes.Buffer
		if err := s3(ctx, &b, bucket+"?"+params.Encode()); err != nil {
			return nil, err
		}
		var page listing
		if err := xml.Unmarshal(b.Bytes(), &page); err != nil {
			return nil, err
		}
		keys = append(keys, page.Keys...)
		if !page.Truncated {
			return keys, nil
		}
		if page.Next == "" || page.Next == params.Get("continuation-token") {
			return nil, fmt.Errorf("invalid listing token")
		}
		params.Set("continuation-token", page.Next)
	}
}

func auditObject(ctx context.Context, key, task string, width, height int) error {
	f, err := os.CreateTemp("", "pymgrid-audit-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var headers bytes.Buffer
	if err = s3(ctx, &headers, "-D", "-", "-o", f.Name(), bucket+"/"+key); err != nil {
		return err
	}
	if !strings.Contains(strings.ToLower(headers.String()), "x-amz-meta-input-id: "+task+"\r\n") {
		return fmt.Errorf("wrong input ID for %s", key)
	}
	img, err := png.Decode(f)
	if err != nil {
		return err
	}
	if img.Bounds().Dx() != width || img.Bounds().Dy() != height {
		return fmt.Errorf("wrong dimensions for %s", key)
	}
	return nil
}

func audit(ctx context.Context, db *sql.DB, id string) (int, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.id,t.output_key,j.target_width,j.target_height FROM tasks t JOIN jobs j ON j.id=t.job_id WHERE j.id=$1 AND j.status='succeeded'`, id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	expected := map[string]bool{}
	var width, height int
	for rows.Next() {
		var task, key string
		if err = rows.Scan(&task, &key, &width, &height); err != nil {
			return 0, err
		}
		if key != id+"/"+task+".png" || expected[key] {
			return 0, fmt.Errorf("invalid output mapping")
		}
		expected[key] = true
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if len(expected) == 0 {
		return 0, fmt.Errorf("job must exist and have succeeded")
	}
	keys, err := objectKeys(ctx, id)
	if err != nil {
		return 0, err
	}
	if err = checkKeys(expected, keys); err != nil {
		return 0, err
	}
	for key := range expected {
		if err = auditObject(ctx, key, strings.TrimSuffix(strings.TrimPrefix(key, id+"/"), ".png"), width, height); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}
