package task

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRecoverBackoffMinutes 退避序列：5 / 15 / 30 / 60 / 120（封顶）
func TestRecoverBackoffMinutes(t *testing.T) {
	assert.Equal(t, 5, recoverBackoffMinutes(1))
	assert.Equal(t, 15, recoverBackoffMinutes(2))
	assert.Equal(t, 30, recoverBackoffMinutes(3))
	assert.Equal(t, 60, recoverBackoffMinutes(4))
	assert.Equal(t, 120, recoverBackoffMinutes(5))
	assert.Equal(t, 120, recoverBackoffMinutes(99))
}
