package r2

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Resolve only keys belonging to this bucket. Never download an arbitrary URL.
func (c *Client) productKey(raw string) string {
	if base := strings.TrimRight(c.cfg.PublicBaseURL, "/"); base != "" {
		raw = strings.TrimPrefix(raw, base+"/")
	}
	key := strings.TrimPrefix(raw, "/")
	if !ValidProductImageKey(key) {
		return ""
	}
	return key
}

// GenerateVariants publishes a prefix only after the entire set is stored.
// The content digest makes the CDN URLs immutable even if a key is replaced.
func (c *Client) GenerateVariants(ctx context.Context, raw, script string) (string, error) {
	key := c.productKey(raw)
	if key == "" {
		return "", nil
	}
	obj, err := c.s3Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.cfg.Bucket), Key: aws.String(key)})
	if err != nil {
		return "", err
	}
	defer obj.Body.Close()
	const limit = 20 << 20
	data, err := io.ReadAll(io.LimitReader(obj.Body, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", fmt.Errorf("image exceeds 20 MiB")
	}
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return "", fmt.Errorf("invalid image format")
	}
	dir, err := os.MkdirTemp("", "magic-image-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	input := filepath.Join(dir, "input")
	if err = os.WriteFile(input, data, 0600); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "node", script, input, dir)
	cmd.Env = []string{"VIPS_CONCURRENCY=1", "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
	if err = cmd.Run(); err != nil {
		return "", fmt.Errorf("resize: %w", err)
	}
	prefix := fmt.Sprintf("variants/v1/%x/", sha256.Sum256(data))
	for _, width := range []int{160, 480, 960, 1600} {
		name := fmt.Sprintf("%d.webp", width)
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if http.DetectContentType(body) != "image/webp" {
			return "", fmt.Errorf("invalid WebP output")
		}
		_, err = c.s3Client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(c.cfg.Bucket), Key: aws.String(prefix + name), Body: bytes.NewReader(body),
			ContentType: aws.String("image/webp"), CacheControl: aws.String("public, max-age=31536000, immutable"),
		})
		if err != nil {
			return "", err
		}
	}
	return prefix, nil
}
