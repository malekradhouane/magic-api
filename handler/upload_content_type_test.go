package handler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateContentTypeAllowsJpegAndPngOnly(t *testing.T) {
	ct, ext, err := validateContentType("image/jpeg")
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", ct)
	require.Equal(t, "jpg", ext)

	ct, ext, err = validateContentType("image/png")
	require.NoError(t, err)
	require.Equal(t, "image/png", ct)
	require.Equal(t, "png", ext)

	ct, _, err = validateContentType(" image/jpg ; charset=binary ")
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", ct)

	for _, rejected := range []string{"image/webp", "image/gif", "image/avif", "image/svg+xml", "text/plain"} {
		_, _, err := validateContentType(rejected)
		require.Error(t, err, rejected)
	}
}
