package ownerauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	require.NoError(t, err)

	ok, err := VerifyPassword("correct horse battery staple", hash)
	assert.NoError(t, err)
	assert.True(t, ok)

	ok, err = VerifyPassword("wrong password", hash)
	assert.NoError(t, err)
	assert.False(t, ok)
}

func TestMaskPhone(t *testing.T) {
	assert.Equal(t, "+234801****601", MaskPhone("+2348012345601"))
}
