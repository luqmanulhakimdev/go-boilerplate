package helper

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Ptr returns a pointer to the given value.
func Ptr[T any](v T) *T {
	return &v
}

// Deref returns the value pointed to by p, or the zero value of T if p is nil.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// Pagination holds normalized pagination query parameters.
type Pagination struct {
	Page    int
	PerPage int
}

// Normalize ensures valid pagination bounds.
func (p Pagination) Normalize(defaultPerPage, maxPerPage int) Pagination {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 {
		p.PerPage = defaultPerPage
	}
	if p.PerPage > maxPerPage {
		p.PerPage = maxPerPage
	}
	return p
}

// Offset returns the SQL OFFSET value.
func (p Pagination) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// PageMeta holds pagination metadata returned in API responses.
type PageMeta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// NewPageMeta calculates PageMeta from total items and pagination parameters.
func NewPageMeta(page, perPage int, total int64) PageMeta {
	totalPages := 0
	if perPage > 0 && total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(perPage)))
	}
	return PageMeta{
		Page:       page,
		PerPage:    perPage,
		TotalItems: total,
		TotalPages: totalPages,
	}
}

// HashPassword hashes a plaintext password using bcrypt.
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// CheckPassword compares a bcrypt hashed password with a plaintext candidate.
func CheckPassword(hashedPassword, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password)) == nil
}

var nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify converts a string into a URL-friendly lowercase slug.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = nonAlphanumeric.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// RandomHex generates a cryptographically secure random hex string of n bytes (2*n characters).
func RandomHex(nBytes int) (string, error) {
	if nBytes <= 0 {
		return "", nil
	}
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
