package helper

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPtrAndDeref(t *testing.T) {
	p := Ptr("hello")
	require.NotNil(t, p)
	assert.Equal(t, "hello", Deref(p))

	var nilPtr *int
	assert.Equal(t, 0, Deref(nilPtr))
}

func TestPagination(t *testing.T) {
	p := Pagination{Page: 0, PerPage: 500}.Normalize(20, 100)
	assert.Equal(t, 1, p.Page)
	assert.Equal(t, 100, p.PerPage)
	assert.Equal(t, 0, p.Offset())

	p2 := Pagination{Page: 3, PerPage: 15}.Normalize(20, 100)
	assert.Equal(t, 30, p2.Offset())

	meta := NewPageMeta(2, 10, 25)
	assert.Equal(t, 3, meta.TotalPages)
	assert.Equal(t, int64(25), meta.TotalItems)
}

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("s3cr3tPass!")
	require.NoError(t, err)
	assert.NotEqual(t, "s3cr3tPass!", hash)
	assert.True(t, CheckPassword(hash, "s3cr3tPass!"))
	assert.False(t, CheckPassword(hash, "wrong-password"))
}

func TestSlugify(t *testing.T) {
	assert.Equal(t, "hello-world-2026", Slugify("  Hello, World! 2026  "))
	assert.Equal(t, "go-gin-boilerplate", Slugify("Go / Gin_Boilerplate"))
}

func TestRandomHex(t *testing.T) {
	s, err := RandomHex(16)
	require.NoError(t, err)
	assert.Len(t, s, 32)
}
