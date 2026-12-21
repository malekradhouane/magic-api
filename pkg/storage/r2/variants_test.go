package r2

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/require"
)

func TestProductKey(t *testing.T) {
	c := Client{cfg: Config{PublicBaseURL: "https://cdn.magic.tn/"}}
	for _, url := range []string{"products/a.jpg", "/products/a.jpg", "https://cdn.magic.tn/products/a.jpg"} {
		require.Equal(t, "products/a.jpg", c.productKey(url))
	}
	for _, url := range []string{"https://other.example/products/a.jpg", "products/../file.png", "variants/160.webp", "products/file.jpg?token=abc"} {
		require.Empty(t, c.productKey(url))
	}
}

type photoTransport func(*http.Request) (*http.Response, error)

func (f photoTransport) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestGenerateVariants(t *testing.T) {
	const script = "../../../tools/product-images/resize.cjs"
	if _, err := os.Stat("../../../tools/product-images/node_modules/sharp"); err != nil {
		t.Skip("npm ci in tools/product-images to run the Sharp integration")
	}
	var src bytes.Buffer
	require.NoError(t, png.Encode(&src, image.NewRGBA(image.Rect(0, 0, 320, 480))))
	for _, fail := range []bool{false, true} {
		var uploads []string
		transport := photoTransport(func(req *http.Request) (*http.Response, error) {
			res := &http.Response{StatusCode: 200, Header: make(http.Header), Body: http.NoBody, Request: req}
			if req.Method == "GET" {
				require.Equal(t, "/bucket/products/photo.png", req.URL.Path)
				res.Body = io.NopCloser(bytes.NewReader(src.Bytes()))
				res.ContentLength = int64(src.Len())
				return res, nil
			}
			require.Equal(t, "PUT", req.Method)
			require.Equal(t, "public, max-age=31536000, immutable", req.Header.Get("Cache-Control"))
			require.Equal(t, "image/webp", req.Header.Get("Content-Type"))
			require.True(t, strings.HasPrefix(req.URL.Path, "/bucket/variants/v1/"))
			uploads = append(uploads, req.URL.Path)
			if fail && len(uploads) == 3 {
				res.StatusCode = 403
			}
			return res, nil
		})
		client := s3.New(s3.Options{BaseEndpoint: aws.String("https://mock.invalid"), Region: "auto", Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""), UsePathStyle: true, HTTPClient: transport, RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired})
		c := Client{cfg: Config{Bucket: "bucket"}, s3Client: client}
		prefix, err := c.GenerateVariants(t.Context(), "products/photo.png", script)
		if fail {
			require.Error(t, err)
			require.Empty(t, prefix)
			require.Len(t, uploads, 3)
		} else {
			require.NoError(t, err)
			require.Len(t, uploads, 4)
			for i, name := range []string{"160.webp", "480.webp", "960.webp", "1600.webp"} {
				require.Equal(t, "/bucket/"+prefix+name, uploads[i])
			}
		}
	}
}
