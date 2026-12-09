package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLabel(t *testing.T) {
	assert.Equal(t, `"ch1"`, label(0, "ch1"), "an item with an id is named by its id")
	assert.Equal(t, "#1", label(0, ""), "an item without id is named by its position, from 1")
	assert.Equal(t, "#3", label(2, ""))
}
