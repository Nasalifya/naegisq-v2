// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

package store

import "crypto/rand"

func randRead(b []byte) (int, error) { return rand.Read(b) }
