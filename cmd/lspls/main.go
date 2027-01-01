// SPDX-License-Identifier: MIT
//
// Copyright 2026 Alberto Cavalcante. All rights reserved.
// Use of this source code is governed by a MIT-style license
// that can be found in the LICENSE file.

// Command lspls generates typed code from the LSP specification.
//
// Usage:
//
//	lspls [flags]
//
// Flags:
//
//	--target         Target generator (default: go)
//	-o, --output     Output directory or file (default: stdout)
//	-v, --version    LSP version/git ref (default: 3.17.6, with --repo: the working tree)
//	-t, --types      Comma-separated types to generate (default: all)
//	-p, --package    Go package name (default: protocol)
//	--spec           Path to local metaModel.json
//	--repo           Path to local vscode-languageserver-node clone
//	--proposed       Include proposed/unstable features
//	--dry-run        Print to stdout without writing files
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/albertocavalcante/lspls/fetch"
	"github.com/albertocavalcante/lspls/generator"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// Global flags
	showVersion := flag.Bool("version", false, "Show version information")
	showHelp := flag.Bool("help", false, "Show help")

	// Generator selection
	target := flag.String("target", "go", "Target generator (available: "+strings.Join(generator.List(), ", ")+")")

	// Generate command flags
	output := flag.String("o", "", "Output directory or file (default: stdout)")
	lspVersion := flag.String("v", "", "LSP version or git ref (default: "+fetch.DefaultRef+")")
	types := flag.String("t", "", "Comma-separated types to generate (default: all)")
	packageName := flag.String("p", "protocol", "Package name (for Go: Go package name)")
	specPath := flag.String("spec", "", "Path to local metaModel.json")
	repoDir := flag.String("repo", "", "Path to local vscode-languageserver-node clone")
	proposed := flag.Bool("proposed", false, "Include proposed/unstable features")
	resolveDeps := flag.Bool("resolve-deps", true, "Include transitive type dependencies")
	dryRun := flag.Bool("dry-run", false, "Print to stdout without writing files")
	verbose := flag.Bool("verbose", false, "Verbose output")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `lspls - LSP Protocol Type Generator

Generate typed code from the Language Server Protocol specification.

Usage:
  lspls [flags]

Flags:
  --target string  Target generator (default: go)
                   Available: %s
  -o string        Output directory or file (default: stdout)
  -v string        LSP version or git ref (default: %s,
                   or the working tree with --repo)
  -t string        Comma-separated types to generate (default: all)
  -p string        Package name (default: protocol)
  --spec string    Path to local metaModel.json
  --repo string    Path to local vscode-languageserver-node clone
  --proposed       Include proposed/unstable features
  --resolve-deps   Include transitive type dependencies (default: true)
  --dry-run        Print to stdout without writing files
  --verbose        Verbose output
  --version        Show version information
  --help           Show this help

Examples:
  # Generate Go types to stdout (default)
  lspls

  # Generate to a directory
  lspls -o ./protocol/

  # Generate specific types
  lspls -t InlayHint,InlayHintKind,Position,Range -o ./types.go

  # Use a specific LSP version
  lspls -v release/protocol/3.18.0 -o ./protocol/

  # Use local metaModel.json
  lspls --spec ./metaModel.json -o ./protocol/

  # Generate Protocol Buffers (when available)
  lspls --target=proto -o ./lsp.proto

`, strings.Join(generator.List(), ", "), fetch.DefaultRef)
	}

	flag.Parse()

	if *showHelp {
		flag.Usage()
		return nil
	}

	if *showVersion {
		fmt.Printf("lspls %s (commit: %s, built: %s)\n", version, commit, date)
		fmt.Printf("Available generators: %s\n", strings.Join(generator.List(), ", "))
		return nil
	}

	// Resolve generator
	gen, ok := generator.Get(*target)
	if !ok {
		return fmt.Errorf("unknown generator: %s\nAvailable: %s", *target, strings.Join(generator.List(), ", "))
	}

	// Fetch the specification
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if *verbose {
		fmt.Fprintln(os.Stderr, "Fetching LSP specification...")
	}

	fetchOpts := fetch.Options{
		Ref:       *lspVersion,
		LocalPath: *specPath,
		RepoDir:   *repoDir,
		Timeout:   90 * time.Second,
	}

	result, err := fetch.Fetch(ctx, fetchOpts)
	if err != nil {
		return fmt.Errorf("fetch specification: %w", err)
	}

	if *verbose {
		fmt.Fprintf(os.Stderr, "Loaded LSP %s from %s\n", result.Model.Version.Version, result.Source)
		if result.CommitHash != "" {
			fmt.Fprintf(os.Stderr, "Commit: %s\n", result.CommitHash)
		}
		fmt.Fprintf(os.Stderr, "Found %d structures, %d enumerations, %d type aliases\n",
			len(result.Model.Structures),
			len(result.Model.Enumerations),
			len(result.Model.TypeAliases))
		fmt.Fprintf(os.Stderr, "Using generator: %s v%s\n", gen.Metadata().Name, gen.Metadata().Version)
	}

	// A target that is a directory, or is named like one, gets one file per
	// generated part. A file or stdout gets everything in one.
	toDir := !*dryRun && (strings.HasSuffix(*output, "/") || isDir(*output))
	outputDir := ""
	if toDir {
		outputDir = *output
	}

	// Build generator config
	cfg := generator.Config{
		OutputDir:       outputDir,
		ResolveDeps:     *resolveDeps,
		IncludeProposed: *proposed,
		GenerateClient:  true,
		GenerateServer:  true,
		Source:          result.Source,
		Ref:             result.Ref,
		CommitHash:      result.CommitHash,
		LSPVersion:      result.Model.Version.Version,
		Options:         make(map[string]string),
	}
	cfg.Options["package"] = *packageName

	cfg.Types, err = typeFilter(*types, result.Model, *proposed)
	if err != nil {
		return err
	}

	// Generate code
	out, err := gen.Generate(ctx, result.Model, cfg)
	if err != nil {
		return fmt.Errorf("generate code: %w", err)
	}

	// Output
	if *dryRun || *output == "" {
		// Dry run or stdout: there is only one file
		for _, content := range out.Files {
			fmt.Println(string(content))
			break
		}
		return nil
	}

	// Write files
	outputPath := *output
	if toDir {
		// Directory output
		if err := os.MkdirAll(outputPath, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}

		for filename, content := range out.Files {
			path := filepath.Join(outputPath, filename)
			if err := os.WriteFile(path, content, 0o644); err != nil {
				return fmt.Errorf("write %s: %w", filename, err)
			}
			if *verbose {
				fmt.Fprintf(os.Stderr, "Wrote %s\n", path)
			}
		}
	} else {
		// Single file output - use the output path as the filename
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}

		// Write the only file
		for _, content := range out.Files {
			if err := os.WriteFile(outputPath, content, 0o644); err != nil {
				return fmt.Errorf("write output: %w", err)
			}
			break
		}

		if *verbose {
			fmt.Fprintf(os.Stderr, "Wrote %s\n", outputPath)
		}
	}

	return nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
