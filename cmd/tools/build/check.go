package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type appInfoMetadata struct {
	Version         string `json:"version"`
	UpdateSchema    int    `json:"update_schema"`
	MigrationSchema int    `json:"migration_schema"`
	InstallLayout   int    `json:"install_layout"`
}

type checkOptions struct {
	AppInfoPath             string
	ExpectedVersion         string
	PreviousVersion         string
	PreviousUpdateSchema    int
	PreviousInstallLayout   int
	PreviousMigrationSchema int
}

var releaseVersionPattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-beta\.(\d+))?$`)

func parseReleaseVersion(value string) ([5]int, error) {
	trimmed := strings.TrimSpace(value)
	m := releaseVersionPattern.FindStringSubmatch(trimmed)
	if m == nil {
		return [5]int{}, fmt.Errorf("version must use the release tag format vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-beta.N: %s", value)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	stable := 1
	beta := 0
	if m[4] != "" {
		stable = 0
		beta, _ = strconv.Atoi(m[4])
	}
	return [5]int{major, minor, patch, stable, beta}, nil
}

func compareReleaseVersions(left, right string) (int, error) {
	lp, err := parseReleaseVersion(left)
	if err != nil {
		return 0, err
	}
	rp, err := parseReleaseVersion(right)
	if err != nil {
		return 0, err
	}
	for i := range lp {
		if lp[i] < rp[i] {
			return -1, nil
		}
		if lp[i] > rp[i] {
			return 1, nil
		}
	}
	return 0, nil
}

func checkReleaseMetadata(opts checkOptions) (appInfoMetadata, error) {
	raw, err := os.ReadFile(opts.AppInfoPath)
	if err != nil {
		return appInfoMetadata{}, fmt.Errorf("application metadata was not found: %s (%w)", opts.AppInfoPath, err)
	}
	var meta appInfoMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return appInfoMetadata{}, fmt.Errorf("invalid appinfo.json: %w", err)
	}
	if _, err := parseReleaseVersion(meta.Version); err != nil {
		return meta, err
	}
	if exp := strings.TrimSpace(opts.ExpectedVersion); exp != "" && meta.Version != exp {
		return meta, fmt.Errorf("appinfo.json version %s does not match expected release %s", meta.Version, exp)
	}
	prev := strings.TrimSpace(opts.PreviousVersion)
	if prev != "" {
		cmp, err := compareReleaseVersions(meta.Version, prev)
		if err != nil {
			return meta, err
		}
		if cmp <= 0 {
			return meta, fmt.Errorf("release version %s must be newer than %s", meta.Version, prev)
		}
		if prev == "v1.2.2" {
			if opts.PreviousUpdateSchema == 0 {
				opts.PreviousUpdateSchema = 1
			}
			if opts.PreviousInstallLayout == 0 {
				opts.PreviousInstallLayout = 1
			}
		}
	}
	if meta.UpdateSchema < 1 {
		return meta, fmt.Errorf("update_schema must be a positive integer")
	}
	if meta.MigrationSchema < 1 {
		return meta, fmt.Errorf("migration_schema must be a positive integer")
	}
	if meta.InstallLayout < 1 {
		return meta, fmt.Errorf("install_layout must be a positive integer")
	}
	if opts.PreviousInstallLayout > 0 {
		if meta.InstallLayout < opts.PreviousInstallLayout {
			return meta, fmt.Errorf("install_layout cannot decrease (%d < %d)", meta.InstallLayout, opts.PreviousInstallLayout)
		}
		if meta.InstallLayout > opts.PreviousInstallLayout && meta.MigrationSchema <= opts.PreviousMigrationSchema {
			return meta, fmt.Errorf("install_layout changed from %d to %d without a newer migration_schema", opts.PreviousInstallLayout, meta.InstallLayout)
		}
	}
	if opts.PreviousUpdateSchema > 0 && meta.UpdateSchema < opts.PreviousUpdateSchema {
		return meta, fmt.Errorf("update_schema cannot decrease (%d < %d)", meta.UpdateSchema, opts.PreviousUpdateSchema)
	}
	if opts.PreviousMigrationSchema > 0 && meta.MigrationSchema < opts.PreviousMigrationSchema {
		return meta, fmt.Errorf("migration_schema cannot decrease (%d < %d)", meta.MigrationSchema, opts.PreviousMigrationSchema)
	}
	return meta, nil
}

func cmdCheck(root string, args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	opts := checkOptions{
		AppInfoPath:     filepath.Join(root, "internal", "appinfo", "appinfo.json"),
		ExpectedVersion: os.Getenv("UTAUTTS_RELEASE_VERSION"),
		PreviousVersion: os.Getenv("UTAUTTS_PREVIOUS_VERSION"),
	}
	fs.StringVar(&opts.AppInfoPath, "appinfo", opts.AppInfoPath, "path to appinfo.json")
	fs.StringVar(&opts.ExpectedVersion, "expected-version", opts.ExpectedVersion, "expected release tag")
	fs.StringVar(&opts.PreviousVersion, "previous-version", opts.PreviousVersion, "previous release tag")
	fs.IntVar(&opts.PreviousUpdateSchema, "previous-update-schema", 0, "previous update_schema")
	fs.IntVar(&opts.PreviousInstallLayout, "previous-install-layout", 0, "previous install_layout")
	fs.IntVar(&opts.PreviousMigrationSchema, "previous-migration-schema", 0, "previous migration_schema")
	if err := fs.Parse(args); err != nil {
		return err
	}
	meta, err := checkReleaseMetadata(opts)
	if err != nil {
		return err
	}
	fmt.Printf("Release metadata OK: version=%s, update_schema=%d, migration_schema=%d, install_layout=%d\n",
		meta.Version, meta.UpdateSchema, meta.MigrationSchema, meta.InstallLayout)
	return nil
}
