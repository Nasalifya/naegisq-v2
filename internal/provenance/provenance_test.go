// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package provenance

import (
	"strings"
	"testing"
)

func TestBannerNamesTheAuthor(t *testing.T) {
	if !strings.Contains(Banner(), "Nasalifya Simbeye") {
		t.Fatal("banner must name the author")
	}
}
