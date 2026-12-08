// Copyright (c) 2025-2026 Nasalifya Simbeye. MIT licence, see LICENSE.

// Package provenance records who made NAegisq. The author details are part of
// the program itself: the demo prints them, and later stages write them into
// the database and sign them into the audit log, so a copy of the project
// carries the author's name with it.
package provenance

// Author details. Original project: ZCAS University final-year project, 2025.
const (
	Author     = "Nasalifya Simbeye"
	Project    = "NAegisQ"
	Origin     = "BSc Computer Science final-year project, ZCAS University, 2025; rebuilt 2026"
	Repository = "https://github.com/Nasalifya/naegisq-v2"
	Contact    = "nasalifya@outlook.com"
)

// Banner is the one-line credit shown by the CLI.
func Banner() string {
	return Project + " by " + Author + " (" + Repository + ")"
}
