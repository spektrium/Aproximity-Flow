package artifacts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

const s3PartSize = 8 << 20

// OpenS3 builds a client that verifies TLS. HTTP is rejected by configuration before this is called.
func OpenS3(endpoint, bucket, region, prefix, access, secret, caFile string, pathStyle bool) (*S3, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pemBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, errors.New("s3 CA file did not contain a certificate")
		}
		transport.TLSClientConfig.RootCAs = pool
	}
	return &S3{
		Endpoint: endpoint, Bucket: bucket, Region: region, Prefix: prefix,
		AccessKey: access, SecretKey: secret, PathStyle: pathStyle,
		Client: &http.Client{
			Transport: transport,
			Timeout:   2 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// S3 is one S3-compatible bucket. Runners never receive its credentials.
type S3 struct {
	Endpoint  string
	Bucket    string
	Region    string
	Prefix    string
	AccessKey string
	SecretKey string
	PathStyle bool
	Client    *http.Client
	Now       func() time.Time
}

func (s *S3) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *S3) key(name string) string {
	prefix := strings.Trim(s.Prefix, "/")
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

// Put streams the body, hashes it, and reads the stored object back before returning.
// A successful HTTP response is not treated as a checksum.
func (s *S3) Put(ctx context.Context, name string, body io.Reader) (int64, string, error) {
	key := s.key(name)
	hash := sha256.New()
	first := make([]byte, s3PartSize)
	n, err := io.ReadFull(io.TeeReader(body, hash), first)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return 0, "", err
	}
	size := int64(n)
	if n < s3PartSize {
		if err := s.putObject(ctx, key, bytes.NewReader(first[:n]), int64(n)); err != nil {
			return 0, "", err
		}
	} else {
		extra, err := s.putMultipart(ctx, key, first, body, hash)
		if err != nil {
			return 0, "", err
		}
		size += extra
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	checked, err := s.hashObject(ctx, key)
	if err != nil {
		_ = s.Delete(ctx, name)
		return 0, "", err
	}
	if checked != sum {
		_ = s.Delete(ctx, name)
		return 0, "", ErrConflict
	}
	return size, sum, nil
}

func (s *S3) putMultipart(ctx context.Context, key string, first []byte, rest io.Reader, hash io.Writer) (int64, error) {
	upload, err := s.createMultipart(ctx, key)
	if err != nil {
		return 0, err
	}
	completed := false
	defer func() {
		if !completed {
			abortCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = s.abortMultipart(abortCtx, key, upload)
			cancel()
		}
	}()
	var parts []string
	var extra int64
	etag, err := s.uploadPart(ctx, key, upload, 1, bytes.NewReader(first), int64(len(first)))
	if err != nil {
		return 0, err
	}
	parts = append(parts, etag)
	number := 2
	for {
		buf := make([]byte, s3PartSize)
		n, err := io.ReadFull(io.TeeReader(rest, hash), buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return extra, err
		}
		if n == 0 {
			break
		}
		etag, err = s.uploadPart(ctx, key, upload, number, bytes.NewReader(buf[:n]), int64(n))
		if err != nil {
			return extra, err
		}
		parts = append(parts, etag)
		extra += int64(n)
		number++
		if n < s3PartSize {
			break
		}
	}
	if err := s.completeMultipart(ctx, key, upload, parts); err != nil {
		return extra, err
	}
	completed = true
	return extra, nil
}

func (s *S3) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	res, err := s.do(ctx, http.MethodGet, s.key(name), "", nil, nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		return nil, ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("s3 get status %d", res.StatusCode)
	}
	return res.Body, nil
}

func (s *S3) Delete(ctx context.Context, name string) error {
	res, err := s.do(ctx, http.MethodDelete, s.key(name), "", nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound {
		return fmt.Errorf("s3 delete status %d", res.StatusCode)
	}
	return nil
}

func (s *S3) putObject(ctx context.Context, key string, body io.Reader, size int64) error {
	res, err := s.do(ctx, http.MethodPut, key, "", body, &size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("s3 put status %d", res.StatusCode)
	}
	return nil
}

func (s *S3) createMultipart(ctx context.Context, key string) (string, error) {
	res, err := s.do(ctx, http.MethodPost, key, "uploads=", nil, nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("s3 create multipart status %d", res.StatusCode)
	}
	id := xmlValue(payload, "UploadId")
	if id == "" {
		return "", ErrInvalid
	}
	return id, nil
}

func (s *S3) uploadPart(ctx context.Context, key, upload string, number int, body io.Reader, size int64) (string, error) {
	query := "partNumber=" + fmt.Sprint(number) + "&uploadId=" + url.QueryEscape(upload)
	res, err := s.do(ctx, http.MethodPut, key, query, body, &size)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("s3 upload part status %d", res.StatusCode)
	}
	etag := strings.Trim(res.Header.Get("ETag"), `"`)
	if etag == "" {
		return "", ErrInvalid
	}
	return etag, nil
}

func (s *S3) completeMultipart(ctx context.Context, key, upload string, parts []string) error {
	var body strings.Builder
	body.WriteString("<CompleteMultipartUpload>")
	for i, etag := range parts {
		fmt.Fprintf(&body, "<Part><PartNumber>%d</PartNumber><ETag>%s</ETag></Part>", i+1, etag)
	}
	body.WriteString("</CompleteMultipartUpload>")
	payload := []byte(body.String())
	size := int64(len(payload))
	res, err := s.do(ctx, http.MethodPost, key, "uploadId="+url.QueryEscape(upload), bytes.NewReader(payload), &size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("s3 complete multipart status %d", res.StatusCode)
	}
	return nil
}

func (s *S3) abortMultipart(ctx context.Context, key, upload string) error {
	res, err := s.do(ctx, http.MethodDelete, key, "uploadId="+url.QueryEscape(upload), nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return nil
}

func (s *S3) hashObject(ctx context.Context, key string) (string, error) {
	body, err := s.openKey(ctx, key)
	if err != nil {
		return "", err
	}
	defer body.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, body); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func (s *S3) openKey(ctx context.Context, key string) (io.ReadCloser, error) {
	res, err := s.do(ctx, http.MethodGet, key, "", nil, nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("s3 verify status %d", res.StatusCode)
	}
	return res.Body, nil
}

func (s *S3) do(ctx context.Context, method, key, query string, body io.Reader, size *int64) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var payload io.Reader
		if body != nil && attempt == 0 {
			payload = body
		} else if body != nil {
			return nil, last
		}
		req, err := http.NewRequestWithContext(ctx, method, s.objectURL(key, query), payload)
		if err != nil {
			return nil, err
		}
		if size != nil {
			req.ContentLength = *size
		}
		s.sign(req, payloadHash(method, body, size))
		client := s.Client
		if client == nil {
			client = http.DefaultClient
		}
		res, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if res.StatusCode >= 500 && method != http.MethodPost {
			res.Body.Close()
			last = fmt.Errorf("s3 status %d", res.StatusCode)
			continue
		}
		return res, nil
	}
	return nil, last
}

func payloadHash(method string, body io.Reader, size *int64) string {
	if body == nil || size == nil || *size == 0 {
		return "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	}
	if method == http.MethodPut || method == http.MethodPost {
		return "UNSIGNED-PAYLOAD"
	}
	return "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
}

func (s *S3) objectURL(key, query string) string {
	endpoint := strings.TrimRight(s.Endpoint, "/")
	escaped := escapeKey(key)
	if s.PathStyle {
		if query == "" {
			return endpoint + "/" + s.Bucket + "/" + escaped
		}
		return endpoint + "/" + s.Bucket + "/" + escaped + "?" + query
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	parsed.Host = s.Bucket + "." + parsed.Host
	parsed.Path = "/" + escaped
	parsed.RawQuery = query
	return parsed.String()
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (s *S3) sign(req *http.Request, payload string) {
	now := s.now()
	amz := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	req.Header.Set("x-amz-date", amz)
	req.Header.Set("x-amz-content-sha256", payload)
	req.Header.Set("host", req.URL.Host)
	canonicalHeaders := "host:" + req.URL.Host + "\n" + "x-amz-content-sha256:" + payload + "\n" + "x-amz-date:" + amz + "\n"
	signed := "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), canonicalQuery(req.URL.RawQuery), canonicalHeaders, signed, payload}, "\n")
	scope := day + "/" + s.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amz + "\n" + scope + "\n" + hex.EncodeToString(sha256Sum([]byte(canonical)))
	signing := hmacSHA(hmacSHA(hmacSHA(hmacSHA([]byte("AWS4"+s.SecretKey), day), s.Region), "s3"), "aws4_request")
	signature := hex.EncodeToString(hmacSHA(signing, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+signature)
}

func canonicalQuery(raw string) string {
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return raw
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var parts []string
	for _, key := range keys {
		items := append([]string{}, values[key]...)
		sort.Strings(items)
		for _, item := range items {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(item))
		}
	}
	return strings.Join(parts, "&")
}

func sha256Sum(body []byte) []byte {
	sum := sha256.Sum256(body)
	return sum[:]
}

func hmacSHA(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func xmlValue(body []byte, tag string) string {
	text := string(body)
	start := strings.Index(text, "<"+tag+">")
	end := strings.Index(text, "</"+tag+">")
	if start < 0 || end < start {
		return ""
	}
	return text[start+len(tag)+2 : end]
}
