package r2

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidProductImageKey(t *testing.T) {
	require.True(t, ValidProductImageKey("products/20261203-chemise-abcd.jpg"))
	require.True(t, ValidProductImageKey("products/catalogue/photo.webp"))
	for _, key := range []string{"", "categories/photo.png", "https://cdn.example.test/products/photo.png", "products/photo.svg", "products/photo.gif", "products/photo.png?query=x"} {
		require.False(t, ValidProductImageKey(key), key)
	}
}

func TestReadProductImageBoundsAndType(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	data, mime, err := readProductImage(bytes.NewReader(png))
	require.NoError(t, err)
	require.Equal(t, png, data)
	require.Equal(t, "image/png", mime)
	_, _, err = readProductImage(bytes.NewReader([]byte("not an image")))
	require.Error(t, err)
	_, _, err = readProductImage(bytes.NewReader(make([]byte, MaxProductImageBytes+1)))
	require.Error(t, err)
}
